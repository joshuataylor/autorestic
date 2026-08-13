# Show changes

Set `show-changes: true` on a location to print what changed after a snapshot is created. autorestic runs `restic diff --metadata` between the new snapshot and its parent and lists each changed path with a label (added, removed, content modified, metadata only, type changed).

```yaml | .autorestic.yml
version: 2

locations:
  etc:
    from: /etc
    to: local
    show-changes: true
```

This is mainly useful for answering "why was a snapshot created when I didn't change anything?". When backing up absolute paths, restic includes the target's parent directories in the snapshot, so a metadata change on `/`, `/home`, or `/Users/you` produces a new snapshot even though the target contents are unchanged (see [restic #5575](https://github.com/restic/restic/issues/5575)). Changes outside the backup target are labelled as parent-directory metadata, and if every change is outside the target autorestic says so explicitly.

For a one-off run use the `--show-changes` flag on `autorestic backup` (see [Backup](/cli/backup)).

> **Note** The first snapshot of a location has no parent, so there is nothing to diff -- autorestic just notes it as the initial snapshot.
