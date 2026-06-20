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

The `--files` flag lists every file with its size, largest first, tagged with
whether it is new, modified, or unchanged compared to the latest snapshot in the
backend. New and modified items are what a real backup would add or update;
unchanged items already exist in the repository.

```bash
autorestic backup-details -l foo --files
```

```text
  1.000 MiB  [unchanged]  /data/big.bin
  4.000 KiB  [unchanged]  /data/sub/small.dat
       32 B  [modified]   /data/keep.txt
       11 B  [new]        /data/new.txt

Total: 1.004 MiB across 4 files
```

For local locations the sizes come from the files on disk, so every file has a
size (including unchanged ones). For Docker volume locations the host cannot see
inside the volume, so sizes fall back to what restic reports and are only shown
for new and modified files. Directories are not listed, as restic does not
report a meaningful directory size during a dry run.

## Specific location

`autorestic` also allows selecting a specific backend for a location with the
`location@backend` syntax. New vs unchanged is decided against that backend's
latest snapshot, so the comparison depends on which backend is used.

```bash
autorestic backup-details -l location@backend
```
