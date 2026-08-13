package internal

import "testing"

func TestGetType(t *testing.T) {

	t.Run("TypeLocal", func(t *testing.T) {
		l := Location{
			Type: "local",
		}
		result, err := l.getType()
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		assertEqual(t, result, TypeLocal)
	})

	t.Run("TypeVolume", func(t *testing.T) {
		l := Location{
			Type: "volume",
		}
		result, err := l.getType()
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		assertEqual(t, result, TypeVolume)
	})

	t.Run("Empty type", func(t *testing.T) {
		l := Location{
			Type: "",
		}
		result, err := l.getType()
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		assertEqual(t, result, TypeLocal)
	})

	t.Run("Invalid type", func(t *testing.T) {
		l := Location{
			Type: "foo",
		}
		_, err := l.getType()
		if err == nil {
			t.Error("expected error")
		}
	})
}

func TestBuildTag(t *testing.T) {
	result := buildTag("foo", "bar")
	expected := "ar:foo:bar"
	assertEqual(t, result, expected)
}

func TestGetLocationTags(t *testing.T) {
	l := Location{
		name: "foo",
	}
	result := l.getLocationTags()
	expected := "ar:location:foo"
	assertEqual(t, result, expected)
}

func TestHasBackend(t *testing.T) {
	t.Run("backend present", func(t *testing.T) {
		l := Location{
			name: "foo",
			To:   []string{"foo", "bar"},
		}
		result := l.hasBackend("foo")
		assertEqual(t, result, true)
	})

	t.Run("backend absent", func(t *testing.T) {
		l := Location{
			name: "foo",
			To:   []string{"bar", "baz"},
		}
		result := l.hasBackend("foo")
		assertEqual(t, result, false)
	})
}

func TestBuildRestoreCommand(t *testing.T) {
	l := Location{
		name: "foo",
	}
	result := buildRestoreCommand(l, "to", "snapshot", []string{"options"})
	expected := []string{"restore", "--target", "to", "--tag", "ar:location:foo", "snapshot", "options"}
	assertSliceEqual(t, result, expected)
}

func TestPathWithinTargets(t *testing.T) {
	targets := []string{"/Users/josh/.config", "/Users/josh/notes"}

	cases := []struct {
		path string
		want bool
	}{
		{"/Users/josh/.config/foo/settings.json", true}, // inside a target
		{"/Users/josh/.config", true},                   // the target itself
		{"/Users/josh/.config/", true},                  // target with restic's trailing slash
		{"/Users/josh/notes/a.md", true},                // inside the other target
		{"/Users/josh/", false},                         // ancestor: parent-dir metadata noise
		{"/Users/", false},                              // ancestor
		{"/Users/josh/.configuration/x", false},         // prefix look-alike, not actually inside
		{"/etc/hosts", false},                           // unrelated
	}
	for _, c := range cases {
		if got := pathWithinTargets(c.path, targets); got != c.want {
			t.Errorf("pathWithinTargets(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestDiffModifierLabel(t *testing.T) {
	cases := map[string]string{
		"+":  "added",
		"-":  "removed",
		"M":  "content modified",
		"M?": "content (possible bitrot)",
		"U":  "metadata only",
		"T":  "type changed",
	}
	for mod, want := range cases {
		if got := diffModifierLabel(mod); got != want {
			t.Errorf("diffModifierLabel(%q) = %q, want %q", mod, got, want)
		}
	}
}
