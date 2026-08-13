package metadata

import (
	"regexp"
)

type skippedExtractor struct {
	re *regexp.Regexp
}

func (e skippedExtractor) Matches(line string) bool {
	return e.re.MatchString(line)
}
func (e skippedExtractor) Extract(metadata *BackupLogMetadata, line string) {
	// Sample line: "skipped creating snapshot"
	// Printed by restic when `--skip-if-unchanged` is set and the new snapshot
	// would be identical to the parent.
	metadata.Skipped = true
}

func NewSkippedExtractor() MetadatExtractor {
	return skippedExtractor{regexp.MustCompile(`(?i)^skipped creating snapshot`)}
}
