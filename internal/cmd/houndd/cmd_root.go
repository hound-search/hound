package houndd

import (
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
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

var (
	_, b, _, _ = runtime.Caller(0)
	basepath   = filepath.Dir(b)
)

func Execute() {
	if err := makeRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

type rootFlags struct {
	ConfigPath string
	Addr       string
	Dev        bool
	V2         bool
	V2DevMode  devmode.Flag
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
		&f.Dev,
		"dev",
		false,
		"enable development mode")
	fs.BoolVar(&f.V2, "uiv2", false, "serve the embedded v2 UI instead of the legacy UI")
	fs.Var(
		&f.V2DevMode,
		"uiv2-dev",
		"serve the v2 UI from Vite (for example, ui:5173)")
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

	ctx := cmd.Context()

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
	ws := web.Start(&cfg, flags.Addr, flags.Dev, builder)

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

	handleShutdown(shutdownCh, idx)

	host := flags.Addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}

	var assets http.Handler
	switch {
	case flags.V2DevMode.IsEnabled():
		assets, err = flags.V2DevMode.GetAssets(ctx, flags.Addr).Build()
	case flags.V2:
		assets, err = ui.AssetsV2()
	case flags.Dev:
		slog.Info("Starting webpack development server", "url", "http://localhost:6081")
		webpack := exec.Command("./node_modules/.bin/webpack", "serve", "--mode", "development")
		webpack.Dir = filepath.Join(basepath, "..", "..", "..")
		webpack.Stdout = os.Stdout
		webpack.Stderr = os.Stderr
		if err := webpack.Start(); err != nil {
			slog.Error("Failed to start webpack development server", "error", err)
		}
	}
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

func handleShutdown(shutdownCh <-chan os.Signal, searchers map[string]*searcher.Searcher) {
	go func() {
		<-shutdownCh
		slog.Info("Graceful shutdown requested")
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
