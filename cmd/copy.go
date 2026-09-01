package cmd

import (
	"fmt"
	"strings"

	"github.com/cupcakearmy/autorestic/internal"
	"github.com/cupcakearmy/autorestic/internal/colors"
	"github.com/cupcakearmy/autorestic/internal/lock"
	"github.com/spf13/cobra"
)

var copyCmd = &cobra.Command{
	Use:   "copy",
	Short: "Copy (reconcile) snapshots to each location's configured copy targets",
	Long: `Copy snapshots to the copy targets configured for each location's "copy:" block.

For every copy pair it runs restic copy filtered by the location tag, so it copies
any snapshots the target is missing and skips the ones already there. Use it to
catch a remote up after a "backup --no-copy" run, or any time the copy target has
fallen behind. Re-running is a cheap no-op.`,
	Run: func(cmd *cobra.Command, args []string) {
		internal.GetConfig()
		err := lock.Lock()
		CheckErr(err)
		defer lock.Unlock()

		selected, err := internal.GetAllOrSelected(cmd, false)
		CheckErr(err)

		errors := 0
		for _, name := range selected {
			// copy reconciles all of a location's copy pairs, so an "@backend"
			// suffix is not meaningful here -- strip it, matching backup.
			locationName := strings.Split(name, "@")[0]
			location, _ := internal.GetLocation(locationName)
			colors.PrimaryPrint("  Copying location \"%s\"  ", locationName)
			for _, e := range location.Copy("") {
				colors.Error.Printf("%s\n\n", e)
				errors++
			}
		}
		if errors > 0 {
			CheckErr(fmt.Errorf("%d errors were found", errors))
		}
	},
}

func init() {
	rootCmd.AddCommand(copyCmd)
	internal.AddFlagsToCommand(copyCmd, false)
}
