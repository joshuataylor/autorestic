# Skip if unchanged

By default restic creates a new snapshot on every backup, even when nothing in the source has changed. Over time this fills the repository with identical snapshots.

Set `skip-if-unchanged: true` on a location to omit creating a snapshot when it would be identical to the parent snapshot. This maps to restic's `--skip-if-unchanged` and requires **restic >= 0.17.0**.

```yaml | .autorestic.yml
version: 2

locations:
  etc:
    from: /etc
    to: local
    skip-if-unchanged: true
```

Because it is a location key, it also applies to backups triggered by `autorestic cron`. For one-off runs you can instead pass the `--skip-if-unchanged` flag to `autorestic backup` (see [Backup](/cli/backup)).

When a snapshot is skipped, autorestic prints `Location unchanged, no snapshot created` and sets `AUTORESTIC_SKIPPED=true` for [hooks](/location/hooks).

> **Note** With absolute source paths, metadata changes on parent folders (`/`, `/home`) can still count as a change and produce a snapshot. Backing up relative paths avoids this.
