# Backup Details

```bash
autorestic backup-details [-l, --location] [-a, --all]
```

Shows how many files and how much data a location contains, without writing
anything to a backend. It runs a dry-run backup, so all options are applied
(including `exclude`, `exclude-file`, etc.). This is handy for gauging how large
a location is and for testing your exclusions before running a real backup.

```bash
# All
autorestic backup-details -a

# Some
autorestic backup-details -l foo -l bar
```

The reported size is the data restic would process from the source, so it does
not depend on which backend is used.

## Specific location

`autorestic` also allows selecting a specific backend for a location with the
`location@backend` syntax.

```bash
autorestic backup-details -l location@backend
```
