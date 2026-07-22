package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cupcakearmy/autorestic/internal"
	"github.com/cupcakearmy/autorestic/internal/colors"
	"github.com/cupcakearmy/autorestic/internal/flags"
	"github.com/cupcakearmy/autorestic/internal/lock"
	"github.com/spf13/cobra"
)

var backupDetailsCmd = &cobra.Command{
	Use:   "backup-details",
	Short: "Show the size and file count for given locations without backing up",
	Long: `Runs a dry-run backup and reports how many files and how much data restic
would process for each location after applying all options (excludes,
exclude-file, etc.). Useful to gauge how large a location is and to test
exclusions before running a real backup.

Pass --files to list each file with its size, largest first. The list can be
narrowed with --limit, --min-size and --status, or emitted as JSON with --json.`,
	Run: func(cmd *cobra.Command, args []string) {
		listFiles, _ := cmd.Flags().GetBool("files")
		limit, _ := cmd.Flags().GetInt("limit")
		minSizeStr, _ := cmd.Flags().GetString("min-size")
		status, _ := cmd.Flags().GetString("status")
		asJSON, _ := cmd.Flags().GetBool("json")

		var minSize uint64
		if minSizeStr != "" {
			parsed, err := parseSize(minSizeStr)
			CheckErr(err)
			minSize = parsed
		}
		switch status {
		case "", "new", "modified", "unchanged":
		default:
			CheckErr(fmt.Errorf(`invalid --status %q: must be new, modified or unchanged`, status))
		}

		// Set before loading config/lock so their informational lines are
		// suppressed and JSON output stays clean.
		flags.JSON = asJSON

		internal.GetConfig()
		err := lock.Lock()
		CheckErr(err)
		defer lock.Unlock()

		opts := internal.BackupDetailsOptions{
			ListFiles: listFiles,
			Limit:     limit,
			MinSize:   minSize,
			Status:    status,
			JSON:      asJSON,
		}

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
			if err := location.BackupDetails(specificBackend, opts); err != nil {
				colors.Error.Printf("%s\n\n", err)
				errors++
			}
		}
		if errors > 0 {
			CheckErr(fmt.Errorf("%d errors were found", errors))
		}
	},
}

// parseSize parses a human size such as "10M", "1.5GiB" or "512k" into bytes.
// Units are binary (1 K == 1024). A bare number is treated as bytes.
func parseSize(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && (s[i] == '.' || (s[i] >= '0' && s[i] <= '9')) {
		i++
	}
	num, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	var mult float64
	switch strings.ToLower(strings.TrimSpace(s[i:])) {
	case "", "b":
		mult = 1
	case "k", "kb", "kib":
		mult = 1 << 10
	case "m", "mb", "mib":
		mult = 1 << 20
	case "g", "gb", "gib":
		mult = 1 << 30
	case "t", "tb", "tib":
		mult = 1 << 40
	default:
		return 0, fmt.Errorf("invalid size unit in %q (use B, K, M, G or T)", s)
	}
	return uint64(num * mult), nil
}

func init() {
	rootCmd.AddCommand(backupDetailsCmd)
	internal.AddFlagsToCommand(backupDetailsCmd, false)
	backupDetailsCmd.Flags().Bool("files", false, "list every file with its size, largest first")
	backupDetailsCmd.Flags().Int("limit", 0, "show only the N largest files (implies --files)")
	backupDetailsCmd.Flags().String("min-size", "", "only list files at least this big, e.g. 10M (implies --files)")
	backupDetailsCmd.Flags().String("status", "", "only list files with this status: new, modified or unchanged (implies --files)")
	backupDetailsCmd.Flags().Bool("json", false, "output as JSON instead of formatted text")
}
