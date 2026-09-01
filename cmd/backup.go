package cmd

import (
	"fmt"
	"strings"

	"github.com/cupcakearmy/autorestic/internal"
	"github.com/cupcakearmy/autorestic/internal/colors"
	"github.com/cupcakearmy/autorestic/internal/lock"
	"github.com/spf13/cobra"
)

var backupCmd = &cobra.Command{
	Use:   "backup",
	Short: "Create backups for given locations",
	Run: func(cmd *cobra.Command, args []string) {
		internal.GetConfig()
		err := lock.Lock()
		CheckErr(err)
		defer lock.Unlock()
		dry, _ := cmd.Flags().GetBool("dry-run")
		skipIfUnchanged, _ := cmd.Flags().GetBool("skip-if-unchanged")
		skipIfTargetsUnchanged, _ := cmd.Flags().GetBool("skip-if-targets-unchanged")
		showChanges, _ := cmd.Flags().GetBool("show-changes")
		noCopy, _ := cmd.Flags().GetBool("no-copy")
		reconcile, _ := cmd.Flags().GetBool("reconcile")

		selected, err := internal.GetAllOrSelected(cmd, false)
		CheckErr(err)

		errors := 0
		for _, name := range selected {
			var splitted = strings.Split(name, "@")
			var specificBackend = ""
			if len(splitted) > 1 {
				specificBackend = splitted[1]
			}
			location, _ := internal.GetLocation(splitted[0])
			errs := location.Backup(internal.BackupOptions{
				Dry:                    dry,
				SkipIfUnchanged:        skipIfUnchanged,
				SkipIfTargetsUnchanged: skipIfTargetsUnchanged,
				ShowChanges:            showChanges,
				SpecificBackend:        specificBackend,
				NoCopy:                 noCopy,
				Reconcile:              reconcile,
			})
			for _, err := range errs {
				colors.Error.Printf("%s\n\n", err)
				errors++
			}
		}
		if errors > 0 {
			CheckErr(fmt.Errorf("%d errors were found", errors))
		}
	},
}

func init() {
	rootCmd.AddCommand(backupCmd)
	internal.AddFlagsToCommand(backupCmd, false)
	backupCmd.Flags().Bool("dry-run", false, "do not write changes, show what would be affected")
	backupCmd.Flags().Bool("skip-if-unchanged", false, "skip creating a snapshot if the location is unchanged since the last backup (requires restic >= 0.17.0)")
	backupCmd.Flags().Bool("skip-if-targets-unchanged", false, "skip the backup when nothing inside the source targets changed, ignoring parent-directory metadata (works around restic #5575 for absolute paths)")
	backupCmd.Flags().Bool("show-changes", false, "after a snapshot is created, print what changed since the parent snapshot (runs restic diff)")
	backupCmd.Flags().Bool("no-copy", false, "skip copying new snapshots to the copy targets (copy: blocks) for this run")
	backupCmd.Flags().Bool("reconcile", false, "after backing up, copy any snapshots the copy targets are missing (not just the new one), healing gaps from --no-copy or missed runs")
}
