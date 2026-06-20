package cmd

import (
	"fmt"
	"strings"

	"github.com/cupcakearmy/autorestic/internal"
	"github.com/cupcakearmy/autorestic/internal/colors"
	"github.com/cupcakearmy/autorestic/internal/lock"
	"github.com/spf13/cobra"
)

var backupDetailsCmd = &cobra.Command{
	Use:   "backup-details",
	Short: "Show the size and file count for given locations without backing up",
	Long: `Runs a dry-run backup and reports how many files and how much data restic
would process for each location after applying all options (excludes,
exclude-file, etc.). Useful to gauge how large a location is and to test
exclusions before running a real backup.`,
	Run: func(cmd *cobra.Command, args []string) {
		internal.GetConfig()
		err := lock.Lock()
		CheckErr(err)
		defer lock.Unlock()

		listFiles, _ := cmd.Flags().GetBool("files")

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
			if err := location.BackupDetails(specificBackend, listFiles); err != nil {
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
	rootCmd.AddCommand(backupDetailsCmd)
	internal.AddFlagsToCommand(backupDetailsCmd, false)
	backupDetailsCmd.Flags().Bool("files", false, "list every file grouped by new/modified/unchanged")
}
