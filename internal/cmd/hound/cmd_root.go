package hound

import (
	"log/slog"
	"os"
	"regexp"
	"strings"

	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hound-search/hound/internal/client"
	"github.com/hound-search/hound/internal/cmd/internal"
	"github.com/hound-search/hound/internal/cmd/internal/logging"
	"github.com/hound-search/hound/internal/index"
)

func Execute() {
	if err := makeRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

type rootFlags struct {
	Host            string
	Repos           []string
	FileRegex       string
	IgnoreFileRegex string
	Context         int
	IgnoreCase      bool
	ShowStats       bool
	LikeGrep        bool
	Logging         logging.Flags
}

func (f *rootFlags) Register(fs *pflag.FlagSet) {
	f.Logging.Register(fs)
	fs.StringVar(
		&f.Host,
		"host",
		"localhost:6080", // TODO(kellegous): from config
		"hound server host")
	fs.StringSliceVar(
		&f.Repos,
		"repo",
		nil,
		"repository to search (can be specified multiple times)")
	fs.StringVar(
		&f.FileRegex,
		"file-regex",
		"",
		"regular expression matching file paths to search")
	fs.StringVar(
		&f.IgnoreFileRegex,
		"ignore-file-regex",
		"",
		"regular expression matching file paths to exclude")
	fs.IntVar(
		&f.Context,
		"context",
		2,
		"number of context lines to show before and after each match")
	fs.BoolVar(
		&f.IgnoreCase,
		"ignore-case",
		false,
		"perform a case-insensitive search")
	fs.BoolVar(
		&f.ShowStats,
		"show-stats",
		false,
		"show search statistics")
	fs.BoolVar(
		&f.LikeGrep,
		"like-grep",
		false,
		"show results in a format similar to grep")
}

func makeRootCmd() *cobra.Command {
	flags := rootFlags{
		Logging: logging.DefaultFlags().WithLevel(slog.LevelWarn),
	}
	cmd := &cobra.Command{
		Use:   "hound",
		Short: "Hound is the Hound search client",
		Long:  `Hound is the Hound search client`,
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if err := runRoot(cmd, &flags, args[0]); err != nil {
				poop.HitFan(err)
			}
		},
	}

	flags.Register(cmd.Flags())
	cmd.AddCommand(internal.MakeVersionCmd())

	return cmd
}

func runRoot(_ *cobra.Command, flags *rootFlags, query string) error {
	slog.SetDefault(flags.Logging.Logger())
	// TODO(kellegous): The hound cli used to load a config file from the user's
	// home directory. It only supported a default host and there were place
	// holders for it to support custom http headers.
	pattern := index.GetRegexpPattern(query, flags.IgnoreCase)
	r, err := regexp.Compile(pattern)
	if err != nil {
		return poop.Chain(err)
	}

	// TODO(kellegous): ignore-file-regex is not wired up at all because it was
	// added after the initial implementation and the CLI was never finished.
	res, repos, err := client.SearchAndLoadRepos(
		&client.Config{
			Host: flags.Host,
		},
		query,
		strings.Join(flags.Repos, ","),
		flags.FileRegex,
		flags.Context,
		flags.IgnoreCase,
		flags.ShowStats)
	if err != nil {
		return poop.Chain(err)
	}

	return poop.Chain(newPresenter(flags.LikeGrep).Present(r, flags.Context, repos, res))
}

// a convenience method for creating a new presenter that is either
// ack-like or grep-like.
func newPresenter(likeGrep bool) client.Presenter {
	if likeGrep {
		return client.NewGrepPresenter(os.Stdout)
	}

	return client.NewAckPresenter(os.Stdout)
}
