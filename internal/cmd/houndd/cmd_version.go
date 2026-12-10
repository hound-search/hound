package houndd

import (
	"fmt"

	"github.com/blang/semver/v4"
	"github.com/spf13/cobra"
)

// TODO(kellegous): Inject this with linker flags in
// the Makefile.
var version = semver.Version{
	Major: 0,
	Minor: 7,
	Patch: 1,
}

func makeVersionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the version number of houndd",
		Long:  `All software has versions. This is houndd's`,
		Run: func(cmd *cobra.Command, args []string) {
			_, _ = fmt.Fprintf(cmd.OutOrStderr(), "houndd v%s\n", version)
		},
	}

	return cmd
}
