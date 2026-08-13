# Backup

```bash
autorestic backup [-l, --location] [-a, --all] [--dry-run] [--skip-if-unchanged] [--skip-if-targets-unchanged] [--show-changes]
```

Performs a backup of all locations if the `-a` flag is passed. To only backup some locations pass one or more `-l` or `--location` flags.

The `--dry-run` flag will do a dry run showing what would have been deleted, but won't touch the actual data.

The `--skip-if-unchanged` flag skips creating a snapshot when the source is identical to the parent snapshot, so identical snapshots don't pile up. Requires restic >= 0.17.0. The same behaviour can be set per location with the `skip-if-unchanged` option (see [Locations](/location)).

> **Note** With absolute source paths, metadata changes on parent folders (`/`, `/home`) can still count as a change and produce a snapshot. Backing up relative paths avoids this.

The `--skip-if-targets-unchanged` flag is autorestic's own answer to that caveat. Instead of relying on restic's root-tree comparison, autorestic runs a dry-run, checks whether anything inside your source targets actually changed (ignoring parent-directory metadata), and skips the backup if nothing did. Use this when `--skip-if-unchanged` keeps making snapshots for absolute paths because an ancestor directory's mtime changed ([restic #5575](https://github.com/restic/restic/issues/5575)). Also settable per location with the `skip-if-targets-unchanged` option. It costs one extra dry-run scan per run.

The `--show-changes` flag prints what changed since the parent snapshot after a snapshot is created, by running `restic diff --metadata`. Changes outside the backup target (parent-directory metadata) are labelled, so a snapshot you didn't expect can be explained -- this is the usual cause when backing up absolute paths ([restic #5575](https://github.com/restic/restic/issues/5575)). Also settable per location with the `show-changes` option.


```bash
# All
autorestic backup -a

# Some
autorestic backup -l foo -l bar
```

## Specific location

`autorestic` also allows selecting specific backends for a location with the `location@backend` syntax.

```bash
autorestic backup -l location@backend
```
