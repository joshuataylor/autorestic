# Skip if targets unchanged

restic's own `skip-if-unchanged` compares the whole snapshot root tree, which includes the parent directories of your backup source. When you back up an absolute path, a metadata change on an ancestor directory (`/`, `/home`, `/Users/you`) makes the tree differ, so a snapshot is created even though your source contents are identical ([restic #5575](https://github.com/restic/restic/issues/5575)). Home directories change constantly, so `skip-if-unchanged` ends up doing nothing for absolute-path backups.

`skip-if-targets-unchanged` is autorestic's workaround. Before backing up, it runs a dry-run and looks at what restic would treat as new or modified. If every change is a parent-directory metadata change outside your source targets, the backup is skipped. If anything inside a target changed -- including a deletion, which bumps its parent directory's mtime -- the backup runs normally.

```yaml | .autorestic.yml
version: 2

locations:
  config:
    from: /Users/you/.config
    to: local
    skip-if-targets-unchanged: true
```

For a one-off run use the `--skip-if-targets-unchanged` flag on `autorestic backup`.

Notes:

- It costs one extra dry-run scan each run (no upload). When something did change, the real backup then runs as usual.
- Pair it with `show-changes` while you build trust in it -- that prints exactly what restic saw.
- This is a bridge until [restic PR #5623](https://github.com/restic/restic/pull/5623) lands, which teaches restic's native `--skip-if-unchanged` to compare only the targets. Once that ships, plain `skip-if-unchanged` will work for absolute paths too.
