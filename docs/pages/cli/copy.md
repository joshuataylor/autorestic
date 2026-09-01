# Copy

```bash
autorestic copy [-l, --location] [-a, --all]
```

Copies snapshots to the copy targets configured for each location's [`copy`](/location/options/copy) block, without taking a new backup. For every copy pair it runs `restic copy` filtered by the location tag, so it copies any snapshots the target is missing and skips the ones already there.

Use it to catch a copy target up after a [`backup --no-copy`](/cli/backup) run, or any time a copy target has fallen behind (for example the target was unreachable during earlier backups). `restic copy` only transfers what's missing, so re-running is a cheap no-op.

```bash
# All locations
autorestic copy -a

# Some locations
autorestic copy -l foo -l bar
```

The same catch-up can be folded into a backup with [`backup --reconcile`](/cli/backup), which takes a new snapshot and then copies whatever the targets are missing in one command.

> **Note** There is no `--dry-run` for `copy`: `restic copy` has no dry-run mode.
