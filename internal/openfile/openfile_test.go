package openfile

import "testing"

func TestOpenURLValidationAndLaunch(t *testing.T) {
	var gotName string
	var gotArgs []string
	old := startCommand
	startCommand = func(name string, args ...string) error {
		gotName = name
		gotArgs = append([]string(nil), args...)
		return nil
	}
	t.Cleanup(func() { startCommand = old })

	for _, bad := range []string{"", "file:///etc/passwd", "javascript:alert(1)", "https://", "not a url"} {
		if err := OpenURL(bad); err == nil {
			t.Errorf("OpenURL(%q) succeeded, want error", bad)
		}
	}
	if gotName != "" {
		t.Fatalf("opener launched for invalid URL: %s %v", gotName, gotArgs)
	}

	target := "https://developers.openai.com/codex/cli"
	if err := OpenURL(" " + target + " "); err != nil {
		t.Fatalf("OpenURL(%q) error = %v", target, err)
	}
	if gotName == "" || len(gotArgs) == 0 || gotArgs[len(gotArgs)-1] != target {
		t.Fatalf("launched %q %v, want target %q", gotName, gotArgs, target)
	}
}
