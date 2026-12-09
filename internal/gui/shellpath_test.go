package gui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMergePath(t *testing.T) {
	sep := string(os.PathListSeparator)
	got := mergePath("/a"+sep+"/b", "", "/b"+sep+sep+"/c", "/a")
	if want := "/a" + sep + "/b" + sep + "/c"; got != want {
		t.Fatalf("mergePath = %q, want %q", got, want)
	}
}

func TestShellPathReadsLoginShell(t *testing.T) {
	sh, err := os.ReadFile("/bin/sh")
	if err != nil || len(sh) == 0 {
		t.Skip("no /bin/sh")
	}
	// A fake shell that prints noise around the PATH, like chatty startup files.
	dir := t.TempDir()
	fake := filepath.Join(dir, "fakesh")
	script := "#!/bin/sh\necho 'welcome!'\nPATH=/from/shell:/usr/bin\nshift 3 2>/dev/null\neval \"$1\"\necho bye\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := shellPath(fake); got != "/from/shell:/usr/bin" {
		t.Fatalf("shellPath = %q", got)
	}
	if got := shellPath(filepath.Join(dir, "missing")); got != "" {
		t.Fatalf("shellPath(missing) = %q, want empty", got)
	}
}
