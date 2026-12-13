package logsyntax

import (
	"strings"
	"testing"
)

func kinds(l Line) string {
	var parts []string
	for _, s := range l {
		parts = append(parts, string(s.Kind)+"="+s.Text)
	}
	return strings.Join(parts, "|")
}

func TestHighlightClaudeLog(t *testing.T) {
	log := strings.Join([]string{
		"tickbox: starting Claude Code on task #84 \"Highlight\"",
		"tickbox: working in /home/me/src",
		"tickbox: model claude-opus-5-5",
		"→ Bash go test ./...",
		"→ Read /home/me/src/main.go",
		"  ✗ Exit code 1 …",
		"",
		"Run `go test` and it **passes**.",
		"```go",
		"x := 1",
		"```",
		"tickbox: Claude finished in 2m3s, 12 turns, $1.20",
		"tickbox: finished; the task is ready for review",
		"tickbox: stopped",
	}, "\n")
	got := Highlight(log)
	want := []string{
		"meta=tickbox:|note= |note=starting Claude Code on task #84 \"Highlight\"",
		"meta=tickbox:|note= |note=working in |=/home/me/src",
		"meta=tickbox:|note= |note=model |=claude-opus-5-5",
		"tool=→ Bash|= |command=go test ./...",
		"tool=→ Read|= |arg=/home/me/src/main.go",
		"error=  ✗ Exit code 1 …",
		"",
		"=Run |code=`go test`|= and it |strong=passes|=.",
		"code=```go",
		"code=x := 1",
		"code=```",
		"meta=tickbox:|note= |ok=Claude finished in 2m3s, 12 turns, $1.20",
		"meta=tickbox:|note= |ok=finished; the task is ready for review",
		"meta=tickbox:|note= |warn=stopped",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for i := range want {
		if k := kinds(got[i]); k != want[i] {
			t.Errorf("line %d:\n got %s\nwant %s", i, k, want[i])
		}
	}
}

func TestHighlightCodexLog(t *testing.T) {
	log := strings.Join([]string{
		"tickbox: permissions: full access",
		"Reading additional input from stdin...",
		"OpenAI Codex v0.177.1",
		"--------",
		"model: glm-5.4",
		"--------",
		"user",
		"You are working on a task",
		"codex",
		"I'll look around.",
		"exec",
		"/usr/bin/bash -lc 'ls -la' in /home/me/src",
		" succeeded in 3ms:",
		"total 36",
		"npm warn deprecated thing",
		"Error: boom",
		"exec",
		"/bin/bash -lc 'false' in /home/me/src",
		" exited 1 in 12ms:",
		"apply patch",
		"patch: completed",
		"diff --git a/x b/x",
		"--- a/x",
		"+++ b/x",
		"@@ -1 +1 @@",
		"-old",
		"+new",
		" same",
		"tokens used",
		"205,033",
		"Done.",
		"2026-12-12T23:33:02.080219Z ERROR codex_core::tools::router: failed",
	}, "\n")
	want := []string{
		"meta=tickbox:|note= |note=permissions: |=full access",
		"output=Reading additional input from stdin...",
		"section=OpenAI Codex v0.177.1",
		"output=--------",
		"note=model: |=glm-5.4",
		"output=--------",
		"section=user",
		"output=You are working on a task",
		"section=codex",
		"=I'll look around.",
		"section=exec",
		"output=/usr/bin/bash -lc |command='ls -la'|output= in /home/me/src",
		"ok= succeeded in 3ms:",
		"output=total 36",
		"warn=npm warn deprecated thing",
		"error=Error: boom",
		"section=exec",
		"output=/bin/bash -lc |command='false'|output= in /home/me/src",
		"error= exited 1 in 12ms:",
		"section=apply patch",
		"ok=patch: completed",
		"hunk=diff --git a/x b/x",
		"hunk=--- a/x",
		"hunk=+++ b/x",
		"hunk=@@ -1 +1 @@",
		"removed=-old",
		"added=+new",
		"output= same",
		"section=tokens used",
		"output=205,033",
		"=Done.",
		"error=2026-12-12T23:33:02.080219Z ERROR codex_core::tools::router: failed",
	}
	got := Highlight(log)
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for i := range want {
		if k := kinds(got[i]); k != want[i] {
			t.Errorf("line %d:\n got %s\nwant %s", i, k, want[i])
		}
	}
}

func TestHighlightStripsEscapes(t *testing.T) {
	got := Highlight("\x1b[32m INFO\x1b[0m ready")
	if k := kinds(got[0]); k != "= INFO ready" {
		t.Errorf("got %s", k)
	}
}

func TestFlatten(t *testing.T) {
	spans := Flatten(Highlight("a\nb `c`"))
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	if b.String() != "a\nb `c`" {
		t.Errorf("flatten lost text: %q", b.String())
	}
	if len(spans) != 2 {
		t.Errorf("want neighbours merged into 2 spans, got %d: %+v", len(spans), spans)
	}
}
