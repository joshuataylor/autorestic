# Backup Details

```bash
autorestic backup-details [-l, --location] [-a, --all] [--files]
```

Shows how many files and how much data a location contains, and how that
compares to what is already in the backend, without writing anything. It runs a
dry-run backup, so all options are applied (including `exclude`, `exclude-file`,
etc.). This is handy for gauging how large a location is and for testing your
exclusions before running a real backup.

The summary reports new, changed and unchanged file counts plus the total files
and size that would be processed.

```bash
# All
autorestic backup-details -a

# Some
autorestic backup-details -l foo -l bar
```

## Listing files

The `--files` flag lists every item grouped by whether it is new, modified, or
unchanged compared to the latest snapshot in the backend.

```bash
autorestic backup-details -l foo --files
```

New and modified items are what a real backup would add or update; unchanged
items already exist in the repository.

## Specific location

`autorestic` also allows selecting a specific backend for a location with the
`location@backend` syntax. New vs unchanged is decided against that backend's
latest snapshot, so the comparison depends on which backend is used.

```bash
autorestic backup-details -l location@backend
```
