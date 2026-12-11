package gui

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestAttachmentsService(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "files", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.bin")
	_ = os.WriteFile(a, []byte("alpha"), 0o644)
	_ = os.WriteFile(b, []byte{0, 1, 2}, 0o644)

	msg, err := s.AttachFiles(task.ID, []string{a, b})
	if err != nil || msg != "✓ Attached 2 files" {
		t.Fatalf("AttachFiles = %q, %v", msg, err)
	}
	if _, err := s.AttachFiles(task.ID, []string{filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("attaching a missing file didn't fail")
	}
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n0000"))
	if msg, err := s.AttachData(task.ID, "shot.png", png); err != nil || !strings.Contains(msg, "shot.png") {
		t.Fatalf("AttachData = %q, %v", msg, err)
	}

	got, _ := db.Task(ctx, task.ID)
	if len(got.Attachments) != 3 {
		t.Fatalf("attachments = %+v", got.Attachments)
	}
	text, err := s.AttachmentPreview(got.Attachments[0].ID)
	if err != nil || text.Kind != "text" || text.Text != "alpha" {
		t.Fatalf("text preview = %+v, %v", text, err)
	}
	other, _ := s.AttachmentPreview(got.Attachments[1].ID)
	if other.Kind != "other" || other.DataURL != "" {
		t.Fatalf("binary preview = %+v", other)
	}
	img, _ := s.AttachmentPreview(got.Attachments[2].ID)
	if img.Kind != "image" || !strings.HasPrefix(img.DataURL, "data:image/png;base64,") {
		t.Fatalf("image preview kind=%s url=%.40s", img.Kind, img.DataURL)
	}

	var opened string
	original := openFile
	openFile = func(p string) error { opened = p; return nil }
	t.Cleanup(func() { openFile = original })
	if _, err := s.OpenAttachment(got.Attachments[0].ID); err != nil || opened != got.Attachments[0].Path {
		t.Fatalf("OpenAttachment opened %q, %v", opened, err)
	}

	if _, err := s.RemoveAttachment(got.Attachments[1].ID); err != nil {
		t.Fatal(err)
	}
	got, _ = db.Task(ctx, task.ID)
	if len(got.Attachments) != 2 {
		t.Fatalf("after remove = %+v", got.Attachments)
	}
}
