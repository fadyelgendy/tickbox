package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestAttachmentsLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "with files", Status: model.StatusTodo}
	if err := s.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(src, []byte("# hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := s.AddAttachment(ctx, task.ID, src)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.AddAttachment(ctx, task.ID, src)
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != "notes.md" || first.Size != 8 || !first.IsText() {
		t.Fatalf("first = %+v", first)
	}
	if filepath.Base(second.Path) != "notes (2).md" {
		t.Fatalf("second stored as %s", second.Path)
	}
	if !strings.HasPrefix(first.Path, s.AttachmentsDir()) {
		t.Fatalf("path %s not under %s", first.Path, s.AttachmentsDir())
	}
	// The copy is independent of the original.
	_ = os.Remove(src)
	if data, err := os.ReadFile(first.Path); err != nil || string(data) != "# hello\n" {
		t.Fatalf("copy = %q, %v", data, err)
	}
	got, _ := s.Task(ctx, task.ID)
	if len(got.Attachments) != 2 {
		t.Fatalf("attachments = %+v", got.Attachments)
	}

	// Delete and undo brings the files back.
	if err := s.DeleteTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreTask(ctx, got); err != nil {
		t.Fatal(err)
	}
	restored, _ := s.Task(ctx, task.ID)
	if len(restored.Attachments) != 2 {
		t.Fatalf("restored attachments = %+v", restored.Attachments)
	}

	if _, err := s.RemoveAttachment(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first.Path); !os.IsNotExist(err) {
		t.Fatalf("file still there: %v", err)
	}
	restored, _ = s.Task(ctx, task.ID)
	if len(restored.Attachments) != 1 || restored.Attachments[0].ID != second.ID {
		t.Fatalf("after remove = %+v", restored.Attachments)
	}
}

func TestAttachRejectsFoldersAndMissingTasks(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "x", Status: model.StatusTodo}
	if err := s.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddAttachment(ctx, task.ID, t.TempDir()); err == nil {
		t.Fatal("attached a folder")
	}
	if _, err := s.AddAttachmentData(ctx, 999, "a.txt", strings.NewReader("x")); err == nil {
		t.Fatal("attached to a missing task")
	}
}

func TestPruneRemovesOrphanedFiles(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "tickbox.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(s.AttachmentsDir(), "4242")
	if err := os.MkdirAll(orphan, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphan kept: %v", err)
	}
}

func TestDetectMime(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]struct {
		data string
		text bool
	}{
		"a.ts":  {"export const x = 1\n", true},
		"b.go":  {"package main\n", true},
		"c.bin": {"\x00\x01\x02\x03", false},
	}
	for name, c := range cases {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte(c.data), 0o644)
		a := model.Attachment{Mime: detectMime(p)}
		if a.IsText() != c.text {
			t.Errorf("%s: mime %s, text=%v", name, a.Mime, a.IsText())
		}
	}
}
