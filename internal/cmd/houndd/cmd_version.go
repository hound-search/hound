package houndd

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hound-search/hound/internal/build"
	"github.com/kellegous/poop"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type versionFlags struct {
	AsJSON bool
}

func (f *versionFlags) Register(fs *pflag.FlagSet) {
	fs.BoolVar(&f.AsJSON, "json", false, "print build information as JSON")
}

func makeVersionCmd() *cobra.Command {
	var flags versionFlags
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the build information of houndd",
		Long:  `All software has versions. This is houndd's`,
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if err := runVersion(cmd, &flags); err != nil {
				poop.HitFan(err)
			}
		},
	}

	flags.Register(cmd.Flags())

	return cmd
}

func runVersion(cmd *cobra.Command, flags *versionFlags) error {
	info := build.ReadInfo()
	if flags.AsJSON {
		return poop.Chain(json.NewEncoder(cmd.OutOrStdout()).Encode(info))
	}
	_, err := fmt.Fprintf(cmd.OutOrStdout(),
		"Version:     %s\nName:        %s\nSHA:         %s\nCommit time: %s\n",
		info.Version, info.Name, info.SHA, info.CommitTime.Format(time.RFC3339))
	return poop.Chain(err)

}
