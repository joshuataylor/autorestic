# Backup Details

```bash
autorestic backup-details [-l, --location] [-a, --all] [--files] [--limit N] [--min-size SIZE] [--status STATUS] [--json]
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

### Narrowing the list

The list can be filtered. Each of these implies `--files`.

- `--limit N` shows only the `N` largest files. The total still counts every matching file.
- `--min-size SIZE` lists only files at least `SIZE` big, e.g. `--min-size 10M`. Units are binary (`K`, `M`, `G`, `T`; `1K` is 1024 bytes). Files whose size cannot be measured (unchanged files on a volume) are always shown.
- `--status STATUS` limits the list to one of `new`, `modified` or `unchanged`.

```bash
# The 20 biggest files a backup would add or change
autorestic backup-details -l foo --limit 20 --status new

# Everything at least 100 MB, to find exclude candidates
autorestic backup-details -l foo --min-size 100M
```

## JSON output

`--json` emits the summary, and the file list when requested, as a single JSON
object per location instead of the formatted text. Filters and `--limit` apply
to the `files` array.

```bash
autorestic backup-details -l foo --files --min-size 10M --json
```

```json
{
  "location": "foo",
  "backend": "myrepo",
  "summary": {
    "files_new": 1,
    "files_changed": 1,
    "files_unmodified": 3,
    "total_files": 5,
    "total_bytes": 2625579
  },
  "files": [
    { "path": "/data/big.bin", "action": "unchanged", "size": 2097152 }
  ]
}
```

A file's `size` is `null` when it cannot be measured.

## Specific location

`autorestic` also allows selecting a specific backend for a location with the
`location@backend` syntax. New vs unchanged is decided against that backend's
latest snapshot, so the comparison depends on which backend is used.

```bash
autorestic backup-details -l location@backend
```
