package internal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cupcakearmy/autorestic/internal/colors"
	"github.com/cupcakearmy/autorestic/internal/flags"
	"github.com/cupcakearmy/autorestic/internal/lock"
	"github.com/cupcakearmy/autorestic/internal/metadata"
	"github.com/robfig/cron"
)

type LocationType string

const (
	TypeLocal  LocationType = "local"
	TypeVolume LocationType = "volume"
)

type HookArray = []string

type LocationForgetOption string

const (
	LocationForgetYes   LocationForgetOption = "yes"
	LocationForgetNo    LocationForgetOption = "no"
	LocationForgetPrune LocationForgetOption = "prune"
)

type Hooks struct {
	Dir         string    `mapstructure:"dir" yaml:"dir"`
	PreValidate HookArray `mapstructure:"prevalidate,omitempty" yaml:"prevalidate,omitempty"`
	Before      HookArray `mapstructure:"before,omitempty" yaml:"before,omitempty"`
	After       HookArray `mapstructure:"after,omitempty" yaml:"after,omitempty"`
	Success     HookArray `mapstructure:"success,omitempty" yaml:"success,omitempty"`
	Failure     HookArray `mapstructure:"failure,omitempty" yaml:"failure,omitempty"`
}

type LocationCopy = map[string][]string

type Location struct {
	name         string               `mapstructure:",omitempty" yaml:",omitempty"`
	From         []string             `mapstructure:"from,omitempty" yaml:"from,omitempty"`
	Type         string               `mapstructure:"type,omitempty" yaml:"type,omitempty"`
	To           []string             `mapstructure:"to,omitempty" yaml:"to,omitempty"`
	Hooks        Hooks                `mapstructure:"hooks,omitempty" yaml:"hooks,omitempty"`
	Cron         string               `mapstructure:"cron,omitempty" yaml:"cron,omitempty"`
	Options      Options              `mapstructure:"options,omitempty" yaml:"options,omitempty"`
	ForgetOption LocationForgetOption `mapstructure:"forget,omitempty" yaml:"forget,omitempty"`
	CopyOption   LocationCopy         `mapstructure:"copy,omitempty" yaml:"copy,omitempty"`
	// SkipIfUnchanged omits creating a snapshot if it would be identical to the
	// parent (restic's `--skip-if-unchanged`, requires restic >= 0.17.0).
	SkipIfUnchanged bool `mapstructure:"skip-if-unchanged,omitempty" yaml:"skip-if-unchanged,omitempty"`
	// ShowChanges runs `restic diff` after a snapshot is created and prints what
	// changed since the parent, so you can see what caused the new snapshot.
	ShowChanges bool `mapstructure:"show-changes,omitempty" yaml:"show-changes,omitempty"`
	// SkipIfTargetsUnchanged skips the backup when nothing inside the backup
	// targets changed, ignoring parent-directory metadata. This is autorestic's
	// workaround for restic's --skip-if-unchanged comparing the whole root tree
	// (restic #5575), which makes it ineffective for absolute source paths.
	SkipIfTargetsUnchanged bool `mapstructure:"skip-if-targets-unchanged,omitempty" yaml:"skip-if-targets-unchanged,omitempty"`
}

// BackupOptions carries the per-run backup switches. It replaces a growing list
// of positional booleans on Backup.
type BackupOptions struct {
	Cron                   bool
	Dry                    bool
	SkipIfUnchanged        bool
	SkipIfTargetsUnchanged bool
	ShowChanges            bool
	SpecificBackend        string
	// NoCopy skips the copy-to-remote step for this run even when the location
	// has a copy: block. The local snapshot is still created.
	NoCopy bool
	// Reconcile copies every snapshot the copy targets are missing (matched by the
	// location tag), not just the one created this run, healing gaps left by
	// --no-copy or missed runs. restic copy skips snapshots already present.
	Reconcile bool
}

func GetLocation(name string) (Location, bool) {
	l, ok := GetConfig().Locations[name]
	l.name = name
	return l, ok
}

func (l Location) validate() error {
	if len(l.From) == 0 {
		return fmt.Errorf(`Location "%s" is missing "from" key`, l.name)
	}
	t, err := l.getType()
	if err != nil {
		return err
	}
	switch t {
	case TypeLocal:
		for _, path := range l.From {
			if from, err := GetPathRelativeToConfig(path); err != nil {
				return err
			} else {
				if _, err := os.Stat(from); err != nil {
					return err
				}
			}
		}
	case TypeVolume:
		if len(l.From) > 1 {
			return fmt.Errorf(`location "%s" has more than one docker volume`, l.name)
		}
	}

	if len(l.To) == 0 {
		return fmt.Errorf(`location "%s" has no "to" targets`, l.name)
	}
	// Check if backends are all valid
	for _, to := range l.To {
		_, ok := GetBackend(to)
		if !ok {
			return fmt.Errorf(`location "%s" has an invalid backend "%s"`, l.name, to)
		}
	}

	// Check copy option
	for copyFrom, copyTo := range l.CopyOption {
		if _, ok := GetBackend(copyFrom); !ok {
			return fmt.Errorf(`location "%s" has an invalid backend "%s" in copy option`, l.name, copyFrom)
		}
		if !ArrayContains(l.To, copyFrom) {
			return fmt.Errorf(`location "%s" has an invalid copy from "%s"`, l.name, copyFrom)
		}
		for _, copyToTarget := range copyTo {
			if _, ok := GetBackend(copyToTarget); !ok {
				return fmt.Errorf(`location "%s" has an invalid backend "%s" in copy option`, l.name, copyToTarget)
			}
			if ArrayContains(l.To, copyToTarget) {
				return fmt.Errorf(`location "%s" cannot copy to "%s" as it's already a target`, l.name, copyToTarget)
			}
		}
	}

	// Check if forget type is correct
	if l.ForgetOption != "" {
		if l.ForgetOption != LocationForgetYes && l.ForgetOption != LocationForgetNo && l.ForgetOption != LocationForgetPrune {
			return fmt.Errorf("invalid value for forget option: %s", l.ForgetOption)
		}
	}
	return nil
}

func (l Location) ExecuteHooks(commands []string, options ExecuteOptions) error {
	if len(commands) == 0 {
		return nil
	}
	if l.Hooks.Dir != "" {
		if dir, err := GetPathRelativeToConfig(l.Hooks.Dir); err != nil {
			return err
		} else {
			options.Dir = dir
		}
	}
	colors.Secondary.Println("\nRunning hooks")
	for _, command := range commands {
		colors.Body.Println("> " + command)
		_, out, err := ExecuteCommand(options, "-c", command)
		if err != nil {
			colors.Error.Println(out)
			return err
		}
	}
	colors.Body.Println("")
	return nil
}

func (l Location) getType() (LocationType, error) {
	t := strings.ToLower(l.Type)
	if t == "" || t == "local" {
		return TypeLocal, nil
	} else if t == "volume" {
		return TypeVolume, nil
	}
	return "", fmt.Errorf("invalid location type \"%s\"", l.Type)
}

func buildTag(parts ...string) string {
	parts = append([]string{"ar"}, parts...)
	return strings.Join(parts, ":")
}

func (l Location) getLocationTags() string {
	return buildTag("location", l.name)
}

func (l Location) Backup(opts BackupOptions) []error {
	var errors []error
	var backends []string
	colors.PrimaryPrint("  Backing up location \"%s\"  ", l.name)
	t, err := l.getType()
	if err != nil {
		errors = append(errors, err)
		return errors
	}
	cwd, _ := GetPathRelativeToConfig(".")
	options := ExecuteOptions{
		Command: "bash",
		Dir:     cwd,
		Envs: map[string]string{
			"AUTORESTIC_LOCATION": l.name,
		},
	}

	// Hooks before location validation
	if err := l.ExecuteHooks(l.Hooks.PreValidate, options); err != nil {
		errors = append(errors, err)
		goto after
	}

	if err := l.validate(); err != nil {
		errors = append(errors, err)
		goto after
	}

	// Hooks after location validation
	if err := l.ExecuteHooks(l.Hooks.Before, options); err != nil {
		errors = append(errors, err)
		goto after
	}

	// Backup
	if opts.SpecificBackend == "" {
		backends = l.To
	} else {
		if l.hasBackend(opts.SpecificBackend) {
			backends = []string{opts.SpecificBackend}
		} else {
			errors = append(errors, fmt.Errorf("backup location \"%s\" has no backend \"%s\"", l.name, opts.SpecificBackend))
			return errors
		}
	}
	for i, to := range backends {
		backend, _ := GetBackend(to)
		colors.Secondary.Printf("Backend: %s\n", backend.name)
		env, err := backend.getEnv()
		if err != nil {
			errors = append(errors, err)
			continue
		}

		// Autorestic-side "skip if unchanged" that ignores parent-directory
		// metadata, working around restic's root-tree comparison (restic #5575).
		// A dry-run decides whether anything inside the targets actually changed.
		if (opts.SkipIfTargetsUnchanged || l.SkipIfTargetsUnchanged) && !opts.Dry {
			changed, err := l.targetsChanged(t, backend, env)
			if err != nil {
				// Fall through and back up: better a redundant snapshot than a
				// missed one if the check itself failed.
				colors.Error.Println(err)
			} else if !changed {
				colors.Body.Println("Targets unchanged, skipping backup")
				continue
			}
		}

		cmd := []string{"backup"}
		cmd = append(cmd, combineAllOptions("backup", l, backend)...)
		if opts.Cron {
			cmd = append(cmd, "--tag", buildTag("cron"))
		}
		if opts.Dry {
			cmd = append(cmd, "--dry-run")
		}
		// Skip snapshot creation when the location is unchanged. Honours both the
		// CLI flag and the per-location config option.
		if opts.SkipIfUnchanged || l.SkipIfUnchanged {
			cmd = append(cmd, "--skip-if-unchanged")
		}
		cmd = append(cmd, "--tag", l.getLocationTags())
		backupOptions := ExecuteOptions{
			Envs: env,
		}

		var code int = 0
		var out string
		switch t {
		case TypeLocal:
			for _, from := range l.From {
				path, err := GetPathRelativeToConfig(from)
				if err != nil {
					errors = append(errors, err)
					goto after
				}
				cmd = append(cmd, path)
			}
			code, out, err = ExecuteResticCommand(backupOptions, cmd...)
		case TypeVolume:
			ok := CheckIfVolumeExists(l.From[0])
			if !ok {
				errors = append(errors, fmt.Errorf("volume \"%s\" does not exist", l.From[0]))
				continue
			}
			cmd = append(cmd, "/data")
			code, out, err = backend.ExecDocker(l, cmd)
		}

		// Extract metadata
		md := metadata.ExtractMetadataFromBackupLog(out)
		md.ExitCode = fmt.Sprint(code)
		mdEnv := metadata.MakeEnvFromMetadata(&md)
		for k, v := range mdEnv {
			options.Envs[k+"_"+fmt.Sprint(i)] = v
			options.Envs[k+"_"+strings.ToUpper(backend.name)] = v
		}

		// If error save it and continue
		if err != nil {
			colors.Error.Println(out)
			errors = append(errors, fmt.Errorf("%s@%s:\n%s%s", l.name, backend.name, out, err))
			continue
		}

		if md.Skipped {
			colors.Body.Println("Location unchanged, no snapshot created")
		}

		// Copy the snapshot just created. Skipped when --no-copy is set, or when
		// --reconcile is set: reconcile copies the whole location tag once after the
		// backends loop, which subsumes this single-snapshot copy.
		if md.SnapshotID != "" && !opts.NoCopy && !opts.Reconcile {
			errors = append(errors, l.Copy(md.SnapshotID)...)
		}

		// Show what changed since the parent snapshot, so an unexpected snapshot
		// can be explained (e.g. only parent-directory metadata changed).
		if (opts.ShowChanges || l.ShowChanges) && md.SnapshotID != "" && !opts.Dry {
			if err := l.showChanges(t, backend, env, md); err != nil {
				colors.Error.Println(err)
			}
		}
	}

	// Reconcile: copy any snapshots the copy targets are missing (not just the one
	// just created), healing gaps left by --no-copy or missed runs. Run once for
	// the whole location rather than per backend. restic copy can't dry-run, so a
	// dry backup skips it.
	if opts.Reconcile && !opts.NoCopy && !opts.Dry {
		errors = append(errors, l.Copy("")...)
	}

	// After backup hooks
	if err := l.ExecuteHooks(l.Hooks.After, options); err != nil {
		errors = append(errors, err)
	}

after:
	// Success/failure hooks
	var commands []string
	var isSuccess = len(errors) == 0
	if isSuccess {
		commands = l.Hooks.Success
	} else {
		commands = l.Hooks.Failure
	}
	if err := l.ExecuteHooks(commands, options); err != nil {
		errors = append(errors, err)
	}

	// Forget and optionally prune
	if isSuccess && l.ForgetOption != "" && l.ForgetOption != LocationForgetNo {
		err := l.Forget(l.ForgetOption == LocationForgetPrune, false)
		if err != nil {
			errors = append(errors, err)
		}
	}

	if len(errors) == 0 {
		colors.Success.Println("Done")
	}
	return errors
}

// Copy replicates snapshots to the location's copy: targets. A non-empty
// snapshotID copies just that snapshot (the post-backup case). An empty
// snapshotID copies every snapshot matching the location tag that the target is
// missing and skips the rest -- a reconcile that heals gaps left by
// `backup --no-copy` or missed runs. restic copy is idempotent, so re-running is
// cheap: it compares snapshot metadata and dedupes blobs, re-transferring nothing
// already present in the target.
func (l Location) Copy(snapshotID string) []error {
	var errs []error
	if len(l.CopyOption) == 0 {
		colors.Body.Println("No copy targets configured, nothing to do")
		return errs
	}
	for copyFrom, copyTo := range l.CopyOption {
		b1, _ := GetBackend(copyFrom)
		base, err := b1.getEnv()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, copyToTarget := range copyTo {
			b2, _ := GetBackend(copyToTarget)
			colors.Secondary.Println("Copying " + copyFrom + " -> " + copyToTarget)
			env2, err := b2.getEnv()
			if err != nil {
				errs = append(errs, err)
				continue
			}
			// Clone per target so the "2"-suffixed destination vars don't leak into
			// the next target's environment.
			env := map[string]string{}
			for k, v := range base {
				env[k] = v
			}
			for k, v := range env2 {
				env[k+"2"] = v
			}

			cmd := []string{"copy"}
			cmd = append(cmd, combineAllOptions("copy", l, b1)...)
			if snapshotID != "" {
				cmd = append(cmd, snapshotID)
			} else {
				// Reconcile: let restic pick every snapshot for this location the
				// target is missing.
				cmd = append(cmd, "--tag", l.getLocationTags())
			}
			if _, out, err := ExecuteResticCommand(ExecuteOptions{Envs: env}, cmd...); err != nil {
				colors.Error.Println(out)
				errs = append(errs, err)
			}
		}
	}
	return errs
}

// resticDiffMessage is a single line of restic's `diff --json` output. Only the
// per-item "change" messages are used here; the trailing "statistics" message is
// ignored.
type resticDiffMessage struct {
	MessageType string `json:"message_type"` // "change" | "statistics"
	Path        string `json:"path"`
	Modifier    string `json:"modifier"`
}

// diffModifierLabel maps a restic diff modifier to a human label. See restic
// cmd/restic/cmd_diff.go: "+" added, "-" removed, "M" content modified,
// "U" metadata (mode/timestamps), "T" type changed, "?" probable bitrot.
func diffModifierLabel(mod string) string {
	switch {
	case strings.Contains(mod, "+"):
		return "added"
	case strings.Contains(mod, "-"):
		return "removed"
	case strings.Contains(mod, "T"):
		return "type changed"
	case strings.Contains(mod, "M"):
		if strings.Contains(mod, "?") {
			return "content (possible bitrot)"
		}
		return "content modified"
	case strings.Contains(mod, "U"):
		return "metadata only"
	default:
		return mod
	}
}

// resolvedTargets returns the absolute source paths restic backed up. They are
// used to tell changes inside the backup target apart from parent-directory
// metadata changes, which are the usual cause of an unexpected snapshot when
// backing up absolute paths (restic issue #5575).
func (l Location) resolvedTargets(t LocationType) []string {
	if t == TypeVolume {
		return []string{"/data"}
	}
	var targets []string
	for _, from := range l.From {
		if p, err := GetPathRelativeToConfig(from); err == nil {
			targets = append(targets, filepath.Clean(p))
		}
	}
	return targets
}

// pathWithinTargets reports whether a restic diff path is at or below one of the
// backup targets, as opposed to an ancestor directory of a target.
func pathWithinTargets(p string, targets []string) bool {
	c := filepath.Clean(p)
	for _, t := range targets {
		if c == t || strings.HasPrefix(c, t+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// targetsChanged reports whether anything inside the backup targets changed
// since the backend's latest snapshot, IGNORING metadata changes to parent
// directories outside the targets. It runs a dry-run backup and inspects which
// items restic would treat as new or modified. This is autorestic's workaround
// for restic's --skip-if-unchanged comparing the whole root tree (restic #5575),
// which makes it ineffective for absolute source paths.
//
// On any error it returns true (changed) so the caller backs up rather than
// wrongly skipping.
func (l Location) targetsChanged(t LocationType, backend Backend, env map[string]string) (bool, error) {
	// Match the exact paths and options a real backup uses, so restic selects the
	// same parent snapshot (parent matching is by --group-by host,paths).
	cmd := []string{"backup", "--dry-run", "--json", "--verbose=2"}
	cmd = append(cmd, combineAllOptions("backup", l, backend)...)
	cmd = append(cmd, "--tag", l.getLocationTags())

	cwd, _ := GetPathRelativeToConfig(".")
	var out string
	var err error
	switch t {
	case TypeLocal:
		for _, from := range l.From {
			path, err := GetPathRelativeToConfig(from)
			if err != nil {
				return true, err
			}
			cmd = append(cmd, path)
		}
		// Silent: this is an internal probe; its --verbose=2 JSON would otherwise
		// flood the terminal under a global --verbose.
		_, out, err = ExecuteResticCommand(ExecuteOptions{Envs: env, Dir: cwd, Silent: true}, cmd...)
	case TypeVolume:
		cmd = append(cmd, "/data")
		_, out, err = backend.ExecDocker(l, cmd)
	}
	if err != nil {
		return true, fmt.Errorf("could not check for changes: %s", out)
	}

	targets := l.resolvedTargets(t)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var msg resticBackupMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		if msg.MessageType != "verbose_status" {
			continue
		}
		// A new/modified item inside a target is a real change. Ancestor
		// directories restic reports as "modified" fall outside the targets and
		// are ignored -- they are the parent-metadata noise from #5575. A deletion
		// inside a target bumps its containing directory's mtime, which restic
		// reports as a modified item inside the target, so deletions are caught.
		if msg.Action != "new" && msg.Action != "modified" {
			continue
		}
		if pathWithinTargets(msg.Item, targets) {
			return true, nil
		}
	}
	return false, nil
}

// showChanges runs `restic diff` between the parent snapshot and the one just
// created, printing what changed. Changes outside the backup target (parent
// directory metadata) are labelled so an unexpected snapshot can be explained.
func (l Location) showChanges(t LocationType, backend Backend, env map[string]string, md metadata.BackupLogMetadata) error {
	if md.ParentSnapshotID == "" {
		colors.Body.Println("Initial snapshot -- nothing to compare against")
		return nil
	}

	// --metadata makes restic report metadata-only changes ("U"), which are what
	// trigger a snapshot when only a parent directory's mtime/mode changed.
	cmd := []string{"diff", "--metadata", "--json", md.ParentSnapshotID, md.SnapshotID}
	var out string
	var err error
	switch t {
	case TypeLocal:
		cwd, _ := GetPathRelativeToConfig(".")
		// Silent: we parse and reprint this ourselves; the raw --json stream would
		// otherwise duplicate the output under a global --verbose.
		_, out, err = ExecuteResticCommand(ExecuteOptions{Envs: env, Dir: cwd, Silent: true}, cmd...)
	case TypeVolume:
		_, out, err = backend.ExecDocker(l, cmd)
	}
	if err != nil {
		colors.Error.Println(out)
		return fmt.Errorf("could not diff snapshots %s..%s: %w", md.ParentSnapshotID, md.SnapshotID, err)
	}

	targets := l.resolvedTargets(t)
	var changes []resticDiffMessage
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var msg resticDiffMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		if msg.MessageType == "change" {
			changes = append(changes, msg)
		}
	}

	colors.Secondary.Printf("Changed since parent snapshot %s:\n", md.ParentSnapshotID)
	if len(changes) == 0 {
		colors.Body.Println("  no path-level changes reported")
		return nil
	}

	withinTarget := 0
	for _, c := range changes {
		if pathWithinTargets(c.Path, targets) {
			withinTarget++
		}
	}

	const maxLines = 100
	for i, c := range changes {
		if i >= maxLines {
			colors.Faint.Printf("  ... and %d more (run: restic diff --metadata %s %s)\n", len(changes)-maxLines, md.ParentSnapshotID, md.SnapshotID)
			break
		}
		note := ""
		if !pathWithinTargets(c.Path, targets) {
			note = "  (parent directory metadata, outside backup target)"
		}
		colors.Body.Printf("  %-3s %s [%s]%s\n", c.Modifier, c.Path, diffModifierLabel(c.Modifier), note)
	}

	if withinTarget == 0 {
		colors.Body.Println("All changes are parent-directory metadata outside your target(s); the target contents are unchanged (restic issue #5575).")
	}
	return nil
}

// resticBackupMessage is a single line of restic's `backup --json` output. Both
// the per-item "verbose_status" messages and the final "summary" message are
// decoded into this struct; only the fields relevant to each type are populated.
type resticBackupMessage struct {
	MessageType string `json:"message_type"`
	// verbose_status
	Action   string `json:"action"`
	Item     string `json:"item"`
	DataSize uint64 `json:"data_size"`
	// summary
	FilesNew            uint64 `json:"files_new"`
	FilesChanged        uint64 `json:"files_changed"`
	FilesUnmodified     uint64 `json:"files_unmodified"`
	TotalFilesProcessed uint64 `json:"total_files_processed"`
	TotalBytesProcessed uint64 `json:"total_bytes_processed"`
}

// humanizeBytes formats a byte count using binary (IEC) units, matching the
// style restic itself uses (e.g. "1.000 MiB").
func humanizeBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.3f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

// BackupDetailsOptions controls what BackupDetails collects and prints.
type BackupDetailsOptions struct {
	ListFiles bool   // print the per-file list
	Limit     int    // show only the N largest files (0 == no limit)
	MinSize   uint64 // only list files at least this big (0 == no minimum)
	Status    string // only list files with this action: new/modified/unchanged ("" == all)
	JSON      bool   // emit machine-readable JSON instead of the formatted output
}

// wantsFiles reports whether the per-file list is needed. Any of the filters
// implies it, since they only make sense against the list.
func (o BackupDetailsOptions) wantsFiles() bool {
	return o.ListFiles || o.Limit > 0 || o.MinSize > 0 || o.Status != ""
}

// BackupDetails runs a dry-run backup so the source can be measured without
// writing anything to the backend. It reports how many files and how much data
// restic would process after applying all options (excludes, exclude-file,
// etc.), which is handy for testing exclusions before a real backup. When a
// file list is requested it also prints every file with its size, tagged as
// new, modified, or unchanged compared to the latest snapshot in the backend.
func (l Location) BackupDetails(specificBackend string, opts BackupDetailsOptions) error {
	if !opts.JSON {
		colors.PrimaryPrint("  Details for location \"%s\"  ", l.name)
	}
	t, err := l.getType()
	if err != nil {
		return err
	}
	if err := l.validate(); err != nil {
		return err
	}

	// New vs unchanged is decided against a backend's latest snapshot, so unlike
	// the processed size this can differ per backend. Use the requested one if
	// given, otherwise the first.
	var to string
	if specificBackend == "" {
		to = l.To[0]
	} else if l.hasBackend(specificBackend) {
		to = specificBackend
	} else {
		return fmt.Errorf("location \"%s\" has no backend \"%s\"", l.name, specificBackend)
	}

	backend, _ := GetBackend(to)
	if !opts.JSON {
		colors.Secondary.Printf("Backend: %s\n", backend.name)
	}
	env, err := backend.getEnv()
	if err != nil {
		return err
	}

	cmd := []string{"backup", "--dry-run", "--json"}
	if opts.wantsFiles() {
		// verbose=2 makes restic emit a verbose_status line per item.
		cmd = append(cmd, "--verbose=2")
	}
	cmd = append(cmd, combineAllOptions("backup", l, backend)...)
	cmd = append(cmd, "--tag", l.getLocationTags())

	cwd, _ := GetPathRelativeToConfig(".")
	var out string
	switch t {
	case TypeLocal:
		// Pass the same paths Backup() uses so restic matches the parent
		// snapshot correctly (new vs modified vs unchanged). These are usually
		// absolute, which also makes the item paths restic reports back
		// stat-able for accurate sizes (see resolveFileSize).
		for _, from := range l.From {
			path, err := GetPathRelativeToConfig(from)
			if err != nil {
				return err
			}
			cmd = append(cmd, path)
		}
		_, out, err = ExecuteResticCommand(ExecuteOptions{Envs: env, Dir: cwd}, cmd...)
	case TypeVolume:
		if !CheckIfVolumeExists(l.From[0]) {
			return fmt.Errorf("volume \"%s\" does not exist", l.From[0])
		}
		cmd = append(cmd, "/data")
		_, out, err = backend.ExecDocker(l, cmd)
	}
	if err != nil {
		colors.Error.Println(out)
		return err
	}

	// restic emits one JSON object per line; collect per-item entries and the
	// final summary. Non-JSON lines (if any) are ignored.
	var summary resticBackupMessage
	var files []detailFile
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] != '{' {
			continue
		}
		var msg resticBackupMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		switch msg.MessageType {
		case "summary":
			summary = msg
		case "verbose_status":
			// Only real file changes carry a path; "scan_finished" and other
			// status actions have an empty item. Directories are reported with a
			// trailing slash, and restic's size for them is only the tree blob
			// (not the contents), so skip them and list files only.
			isFileAction := msg.Action == "new" || msg.Action == "modified" || msg.Action == "unchanged"
			if opts.wantsFiles() && isFileAction && msg.Item != "" && !strings.HasSuffix(msg.Item, "/") {
				files = append(files, l.resolveFileSize(t, msg))
			}
		}
	}

	// Apply filters, then sort largest first.
	files = filterFiles(files, opts)
	sortFilesBySize(files)

	if opts.JSON {
		return printDetailsJSON(l.name, backend.name, summary, files, opts)
	}

	if opts.wantsFiles() {
		printFileSizes(files, opts)
	}
	colors.PrintDescription("New files", fmt.Sprint(summary.FilesNew))
	colors.PrintDescription("Changed files", fmt.Sprint(summary.FilesChanged))
	colors.PrintDescription("Unchanged files", fmt.Sprint(summary.FilesUnmodified))
	colors.PrintDescription("Total files", fmt.Sprint(summary.TotalFilesProcessed))
	colors.PrintDescription("Total size", humanizeBytes(summary.TotalBytesProcessed))
	colors.Success.Println("Done")
	return nil
}

// detailFile is a single file reported by a dry-run backup, with its size.
type detailFile struct {
	path    string
	action  string
	size    uint64
	hasSize bool
}

// resolveFileSize determines a file's size. For local locations it stats the
// real file on disk, so every file has a size (including unchanged files, which
// restic itself does not report a size for). For volume locations the host
// cannot see inside the container, so it falls back to the size restic reports,
// which is only present for new and modified files.
func (l Location) resolveFileSize(t LocationType, msg resticBackupMessage) detailFile {
	f := detailFile{path: msg.Item, action: msg.Action}
	if t == TypeLocal {
		if info, err := os.Stat(msg.Item); err == nil {
			f.size = uint64(info.Size())
			f.hasSize = true
			return f
		}
	}
	// Fallback: restic only emits data_size for new/modified items.
	if msg.DataSize > 0 || msg.Action == "new" || msg.Action == "modified" {
		f.size = msg.DataSize
		f.hasSize = true
	}
	return f
}

// filterFiles applies the status and minimum-size filters. Files whose size is
// unknown (volume locations) are kept regardless of MinSize, since "cannot
// measure" is not the same as "below the threshold".
func filterFiles(files []detailFile, opts BackupDetailsOptions) []detailFile {
	if opts.Status == "" && opts.MinSize == 0 {
		return files
	}
	filtered := files[:0]
	for _, f := range files {
		if opts.Status != "" && f.action != opts.Status {
			continue
		}
		if opts.MinSize > 0 && f.hasSize && f.size < opts.MinSize {
			continue
		}
		filtered = append(filtered, f)
	}
	return filtered
}

// sortFilesBySize orders files largest first, with unknown sizes last.
func sortFilesBySize(files []detailFile) {
	sort.Slice(files, func(i, j int) bool {
		if files[i].hasSize != files[j].hasSize {
			return files[i].hasSize // known sizes first
		}
		if files[i].size != files[j].size {
			return files[i].size > files[j].size // largest first
		}
		return files[i].path < files[j].path
	})
}

// printFileSizes prints the (already filtered and sorted) files, capped at
// opts.Limit, followed by a total across every matching file.
func printFileSizes(files []detailFile, opts BackupDetailsOptions) {
	if len(files) == 0 {
		colors.Body.Println("\nNo matching files.")
		return
	}

	shown := files
	hidden := 0
	if opts.Limit > 0 && len(files) > opts.Limit {
		shown = files[:opts.Limit]
		hidden = len(files) - opts.Limit
	}

	// Right-align the size column for readability.
	const unknown = "-"
	width := 0
	for _, f := range shown {
		s := unknown
		if f.hasSize {
			s = humanizeBytes(f.size)
		}
		if len(s) > width {
			width = len(s)
		}
	}

	var total uint64
	for _, f := range files {
		if f.hasSize {
			total += f.size
		}
	}

	fmt.Println()
	for _, f := range shown {
		size := unknown
		if f.hasSize {
			size = humanizeBytes(f.size)
		}
		// Pad the action column to the widest tag ("[unchanged]" == 11 chars).
		colors.Body.Printf("  %*s  %-11s  %s\n", width, size, "["+f.action+"]", f.path)
	}
	if hidden > 0 {
		colors.Faint.Printf("  ... %d more not shown\n", hidden)
	}
	colors.Secondary.Printf("\nTotal: %s across %d files\n\n", humanizeBytes(total), len(files))
}

// printDetailsJSON writes the summary and (optionally) file list as a single
// compact JSON object, suitable for scripting. Filters and the limit are
// applied to the files array so it matches what the formatted output would show.
func printDetailsJSON(location, backend string, summary resticBackupMessage, files []detailFile, opts BackupDetailsOptions) error {
	type fileJSON struct {
		Path   string  `json:"path"`
		Action string  `json:"action"`
		Size   *uint64 `json:"size"` // null when the size is unknown
	}
	type detailsJSON struct {
		Location string `json:"location"`
		Backend  string `json:"backend"`
		Summary  struct {
			FilesNew        uint64 `json:"files_new"`
			FilesChanged    uint64 `json:"files_changed"`
			FilesUnmodified uint64 `json:"files_unmodified"`
			TotalFiles      uint64 `json:"total_files"`
			TotalBytes      uint64 `json:"total_bytes"`
		} `json:"summary"`
		Files []fileJSON `json:"files,omitempty"`
	}

	var payload detailsJSON
	payload.Location = location
	payload.Backend = backend
	payload.Summary.FilesNew = summary.FilesNew
	payload.Summary.FilesChanged = summary.FilesChanged
	payload.Summary.FilesUnmodified = summary.FilesUnmodified
	payload.Summary.TotalFiles = summary.TotalFilesProcessed
	payload.Summary.TotalBytes = summary.TotalBytesProcessed

	if opts.wantsFiles() {
		limited := files
		if opts.Limit > 0 && len(files) > opts.Limit {
			limited = files[:opts.Limit]
		}
		payload.Files = make([]fileJSON, 0, len(limited))
		for _, f := range limited {
			entry := fileJSON{Path: f.path, Action: f.action}
			if f.hasSize {
				size := f.size
				entry.Size = &size
			}
			payload.Files = append(payload.Files, entry)
		}
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}

func (l Location) Forget(prune bool, dry bool) error {
	colors.PrimaryPrint("Forgetting for location \"%s\"", l.name)

	backendsToForget := l.To
	for _, copyBackends := range l.CopyOption {
		backendsToForget = append(backendsToForget, copyBackends...)
	}

	for _, to := range backendsToForget {
		backend, _ := GetBackend(to)
		colors.Secondary.Printf("For backend \"%s\"\n", backend.name)
		env, err := backend.getEnv()
		if err != nil {
			return nil
		}
		options := ExecuteOptions{
			Envs: env,
		}
		cmd := []string{"forget", "--tag", l.getLocationTags()}
		if prune {
			cmd = append(cmd, "--prune")
		}
		if dry {
			cmd = append(cmd, "--dry-run")
		}
		cmd = append(cmd, combineAllOptions("forget", l, backend)...)
		_, out, err := ExecuteResticCommand(options, cmd...)
		if err != nil {
			colors.Error.Println(out)
			return err
		}
	}
	colors.Success.Println("Done")
	return nil
}

func (l Location) hasBackend(backend string) bool {
	for _, b := range l.To {
		if b == backend {
			return true
		}
	}
	return false
}

func buildRestoreCommand(l Location, to string, snapshot string, options []string) []string {
	base := []string{"restore", "--target", to, "--tag", l.getLocationTags(), snapshot}
	base = append(base, options...)
	return base
}

func (l Location) Restore(to, from string, force bool, snapshot string, options []string) error {
	if from == "" {
		from = l.To[0]
	} else if !l.hasBackend(from) {
		return fmt.Errorf("invalid backend: \"%s\"", from)
	}

	if snapshot == "" {
		snapshot = "latest"
	}

	colors.PrimaryPrint("Restoring location \"%s\"", l.name)
	backend, _ := GetBackend(from)
	colors.Secondary.Printf("Restoring %s@%s → %s\n", snapshot, backend.name, to)

	t, err := l.getType()
	if err != nil {
		return err
	}
	switch t {
	case TypeLocal:
		to, err = filepath.Abs(to)
		if err != nil {
			return err
		}
		// Check if target is empty
		if !force {
			notEmptyError := fmt.Errorf("target %s is not empty", to)
			_, err = os.Stat(to)
			if err == nil {
				files, err := ioutil.ReadDir(to)
				if err != nil {
					return err
				}
				if len(files) > 0 {
					return notEmptyError
				}
			} else {
				if !os.IsNotExist(err) {
					return err
				}
			}
		}
		err = backend.Exec(buildRestoreCommand(l, to, snapshot, options))
	case TypeVolume:
		_, _, err = backend.ExecDocker(l, buildRestoreCommand(l, "/", snapshot, options))
	}
	if err != nil {
		return err
	}
	colors.Success.Println("Done")
	return nil
}

func (l Location) RunCron() error {
	if l.Cron == "" {
		return nil
	}

	schedule, err := cron.ParseStandard(l.Cron)
	if err != nil {
		return err
	}
	last := time.Unix(lock.GetCron(l.name), 0)
	next := schedule.Next(last)
	now := time.Now()
	if now.After(next) {
		lock.SetCron(l.name, now.Unix())
		errs := l.Backup(BackupOptions{Cron: true})
		if len(errs) > 0 {
			return fmt.Errorf("Failed to backup location \"%s\":\n%w", l.name, errors.Join(errs...))
		}
	} else {
		if !flags.CRON_LEAN {
			colors.Body.Printf("Skipping \"%s\", not due yet.\n", l.name)
		}
	}
	return nil
}
