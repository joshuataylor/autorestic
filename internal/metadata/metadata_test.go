package metadata

import "testing"

func TestExtractMetadataSkipped(t *testing.T) {
	log := `using parent snapshot abc12345
Files:           0 new,     0 changed,    10 unmodified
Dirs:            0 new,     0 changed,     3 unmodified
skipped creating snapshot`

	md := ExtractMetadataFromBackupLog(log)
	if !md.Skipped {
		t.Error("expected Skipped to be true for a skipped backup log")
	}
	if md.SnapshotID != "" {
		t.Errorf("expected empty SnapshotID for a skipped backup, got %q", md.SnapshotID)
	}
}

func TestExtractMetadataNotSkipped(t *testing.T) {
	log := `using parent snapshot abc12345
Files:           1 new,     0 changed,    10 unmodified
snapshot 917c7691 saved`

	md := ExtractMetadataFromBackupLog(log)
	if md.Skipped {
		t.Error("expected Skipped to be false for a normal backup log")
	}
	if md.SnapshotID != "917c7691" {
		t.Errorf("expected SnapshotID 917c7691, got %q", md.SnapshotID)
	}
}

func TestMakeEnvFromMetadataSkipped(t *testing.T) {
	md := BackupLogMetadata{Skipped: true}
	env := MakeEnvFromMetadata(&md)
	if env["AUTORESTIC_SKIPPED"] != "true" {
		t.Errorf("expected AUTORESTIC_SKIPPED=true, got %q", env["AUTORESTIC_SKIPPED"])
	}

	md = BackupLogMetadata{Skipped: false}
	env = MakeEnvFromMetadata(&md)
	if env["AUTORESTIC_SKIPPED"] != "false" {
		t.Errorf("expected AUTORESTIC_SKIPPED=false, got %q", env["AUTORESTIC_SKIPPED"])
	}
}
