package houndd

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/kellegous/glue/devmode"
	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hound-search/hound/internal/cmd/internal"
	"github.com/hound-search/hound/internal/cmd/internal/logging"
	"github.com/hound-search/hound/internal/config"
	"github.com/hound-search/hound/internal/searcher"
	"github.com/hound-search/hound/internal/ui"
	"github.com/hound-search/hound/internal/web"
)

const gracefulShutdownSignal = syscall.SIGTERM

const devModeDefault = "default"

func Execute() {
	if err := makeRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

type rootFlags struct {
	ConfigPath string
	Addr       string
	Dev        devMode
	V2UI       bool
	Logging    logging.Flags
}

func (f *rootFlags) Register(fs *pflag.FlagSet) {
	f.Logging.Register(fs)
	fs.StringVar(
		&f.ConfigPath,
		"conf",
		"config.json",
		"path to the config file")
	fs.StringVar(
		&f.Addr,
		"addr",
		":6080",
		"address to listen on")
	fs.BoolVar(
		&f.V2UI,
		"v2-ui",
		false,
		"enable the new V2 UI")
	fs.Var(
		&f.Dev,
		"dev",
		"enable development mode")
	fs.Lookup("dev").NoOptDefVal = devModeDefault
}

func (f *rootFlags) devMode() *devmode.Flag {
	if f.Dev.useDefault {
		if f.V2UI {
			return &devmode.Flag{
				Root: "./ui",
				Port: 6081,
			}
		}

		return &devmode.Flag{
			Root: ".",
			Port: 6081,
		}
	}

	return &f.Dev.flag
}

type devMode struct {
	flag       devmode.Flag
	useDefault bool
}

func (d *devMode) Set(v string) error {
	if v == devModeDefault {
		d.useDefault = true
		return nil
	}

	d.useDefault = false
	return poop.Chain(d.flag.Set(v))
}

func (d *devMode) Type() string {
	return d.flag.Type()
}

func (d *devMode) String() string {
	if d.useDefault {
		return devModeDefault
	}
	if d.flag.IsEnabled() {
		return d.flag.String()
	}
	return "disabled"
}

func makeRootCmd() *cobra.Command {
	flags := rootFlags{
		Logging: logging.DefaultFlags(),
	}

	cmd := &cobra.Command{
		Use:   "houndd",
		Short: "houndd is the Hound search daemon",
		Long:  `houndd is the Hound search daemon`,
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if err := runRoot(cmd, &flags); err != nil {
				poop.HitFan(err)
			}
		},
	}

	flags.Register(cmd.Flags())
	cmd.AddCommand(internal.MakeVersionCmd())

	return cmd
}

func runRoot(cmd *cobra.Command, flags *rootFlags) error {
	slog.SetDefault(flags.Logging.Logger())

	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	var cfg config.Config
	issues, err := cfg.LoadFromFile(flags.ConfigPath)
	if err != nil {
		return poop.Chain(err)
	}

	for _, issue := range issues {
		slog.Warn("config warning",
			slog.String("file", flags.ConfigPath),
			slog.String("path", issue.Path),
			slog.String("code", issue.Code.String()),
			slog.String("message", issue.Message))
	}

	// Shared with the web server so indexing progress can be polled
	// over HTTP (see web.StatusPath) while indexes are building.
	builder := searcher.MakeAll(&cfg)

	// Start the web server on a background routine.
	ws := web.Start(&cfg, flags.Addr, builder)

	// It's not safe to be killed during makeSearchers, so register the
	// shutdown signal here and defer processing it until we are ready.
	shutdownCh := registerShutdownSignal()
	idx, ok, err := makeSearchers(&cfg, builder)
	if err != nil {
		return poop.Chain(err)
	}
	if !ok {
		slog.Warn("Some repositories failed to index")
	} else {
		slog.Info("All indexes built")
	}

	handleShutdown(shutdownCh, cancel, idx)

	host := flags.Addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}

	assets, err := getAssets(ctx, &cfg, flags)
	if err != nil {
		return poop.Chain(err)
	}

	slog.Info("Running server", "url", "http://"+host)
	if mcp := cfg.MCP; mcp.IsEnabled() {
		slog.Info("MCP endpoint available", "url", "http://"+host+mcp.Path)
	}

	// Fully enable the web server now that we have indexes
	return poop.Chain(ws.ServeWithIndex(idx, assets))
}

func makeSearchers(cfg *config.Config, builder *searcher.Builder) (map[string]*searcher.Searcher, bool, error) {
	// Ensure we have a dbpath
	if _, err := os.Stat(cfg.DbPath); err != nil {
		if err := os.MkdirAll(cfg.DbPath, os.ModePerm); err != nil {
			return nil, false, err
		}
	}

	searchers, errs, err := builder.Build()
	if err != nil {
		return nil, false, err
	}

	if len(errs) > 0 {
		// NOTE: This mutates the original config so the repos
		// are not even seen by other code paths.
		for name := range errs {
			delete(cfg.Repos, name)
		}

		return searchers, false, nil
	}

	return searchers, true, nil
}

func getAssets(
	ctx context.Context,
	cfg *config.Config,
	flags *rootFlags,
) (http.Handler, error) {
	if flags.V2UI {
		return ui.AssetsV2(ctx, flags.devMode(), cfg, flags.Addr)
	}
	return ui.AssetsV1(ctx, flags.devMode(), cfg, flags.Addr)
}

func handleShutdown(
	shutdownCh <-chan os.Signal,
	cancel context.CancelFunc,
	searchers map[string]*searcher.Searcher,
) {
	go func() {
		<-shutdownCh
		slog.Info("Graceful shutdown requested")
		cancel()
		for _, s := range searchers {
			s.Stop()
		}

		for _, s := range searchers {
			s.Wait()
		}

		os.Exit(0)
	}()
}

func registerShutdownSignal() <-chan os.Signal {
	shutdownCh := make(chan os.Signal, 1)
	signal.Notify(shutdownCh, gracefulShutdownSignal)
	return shutdownCh
}
