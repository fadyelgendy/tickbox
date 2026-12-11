package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// MaxAttachmentSize is the largest file that can be attached to a task.
const MaxAttachmentSize = 100 << 20

// deletedMarker is left in a deleted task's attachment folder so undo can
// bring the files back; the folder is removed once the marker is old.
const deletedMarker = ".deleted"

// deletedGrace is how long a deleted task's files are kept for undo.
const deletedGrace = 24 * time.Hour

// AttachmentsDir is the folder holding attached files, next to the database.
func (s *Store) AttachmentsDir() string { return s.attachDir }

func (s *Store) taskAttachmentsDir(taskID int64) string {
	return filepath.Join(s.attachDir, strconv.FormatInt(taskID, 10))
}

// Attachments returns a task's attachments, oldest first, with absolute paths.
func (s *Store) Attachments(ctx context.Context, taskID int64) ([]model.Attachment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, task_id, name, path, size, mime, created_at FROM attachments WHERE task_id=? ORDER BY id`, taskID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.Attachment
	for rows.Next() {
		a, err := s.scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Attachment returns one attachment by ID.
func (s *Store) Attachment(ctx context.Context, id int64) (model.Attachment, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, task_id, name, path, size, mime, created_at FROM attachments WHERE id=?`, id)
	a, err := s.scanAttachment(row)
	if err != nil {
		return a, fmt.Errorf("attachment %d: %w", id, ErrNotFound)
	}
	return a, nil
}

func (s *Store) scanAttachment(r rowScanner) (model.Attachment, error) {
	var a model.Attachment
	var created any
	if err := r.Scan(&a.ID, &a.TaskID, &a.Name, &a.Path, &a.Size, &a.Mime, &created); err != nil {
		return a, err
	}
	a.Path = filepath.Join(s.attachDir, filepath.FromSlash(a.Path))
	var err error
	a.CreatedAt, err = scanTime(created)
	return a, err
}

// AddAttachment copies the file at src into tickbox's data folder and
// attaches it to the task.
func (s *Store) AddAttachment(ctx context.Context, taskID int64, src string) (model.Attachment, error) {
	src = expandHome(strings.TrimSpace(src))
	if src == "" {
		return model.Attachment{}, errors.New("no file given")
	}
	info, err := os.Stat(src)
	if err != nil {
		return model.Attachment{}, fmt.Errorf("can't attach %s: %w", src, err)
	}
	if info.IsDir() {
		return model.Attachment{}, fmt.Errorf("%s is a folder; attach files", filepath.Base(src))
	}
	f, err := os.Open(src)
	if err != nil {
		return model.Attachment{}, err
	}
	defer func() { _ = f.Close() }()
	return s.AddAttachmentData(ctx, taskID, filepath.Base(src), f)
}

// AddAttachmentData attaches the contents of r to the task under name.
func (s *Store) AddAttachmentData(ctx context.Context, taskID int64, name string, r io.Reader) (model.Attachment, error) {
	name = cleanFileName(name)
	if err := s.taskExists(ctx, taskID); err != nil {
		return model.Attachment{}, err
	}
	dir := s.taskAttachmentsDir(taskID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return model.Attachment{}, fmt.Errorf("create attachments folder: %w", err)
	}
	_ = os.Remove(filepath.Join(dir, deletedMarker))
	dst, stored, err := createUnique(dir, name)
	if err != nil {
		return model.Attachment{}, err
	}
	written, err := io.Copy(dst, io.LimitReader(r, MaxAttachmentSize+1))
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	full := filepath.Join(dir, stored)
	if err == nil && written > MaxAttachmentSize {
		err = fmt.Errorf("%s is larger than %d MB", name, MaxAttachmentSize>>20)
	}
	if err != nil {
		_ = os.Remove(full)
		return model.Attachment{}, err
	}
	a := model.Attachment{TaskID: taskID, Name: name, Path: full, Size: written, Mime: detectMime(full), CreatedAt: now()}
	rel := strconv.FormatInt(taskID, 10) + "/" + stored
	res, err := s.DB.ExecContext(ctx, `INSERT INTO attachments(task_id, name, path, size, mime, created_at) VALUES (?,?,?,?,?,?)`,
		taskID, a.Name, rel, a.Size, a.Mime, timeString(a.CreatedAt))
	if err != nil {
		_ = os.Remove(full)
		return model.Attachment{}, err
	}
	a.ID, _ = res.LastInsertId()
	_, _ = s.DB.ExecContext(ctx, `UPDATE tasks SET updated_at=? WHERE id=?`, timeString(now()), taskID)
	return a, nil
}

// RemoveAttachment detaches a file from its task and deletes tickbox's copy.
func (s *Store) RemoveAttachment(ctx context.Context, id int64) (model.Attachment, error) {
	a, err := s.Attachment(ctx, id)
	if err != nil {
		return a, err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM attachments WHERE id=?`, id); err != nil {
		return a, err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE tasks SET updated_at=? WHERE id=?`, timeString(now()), a.TaskID)
	if err := os.Remove(a.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return a, err
	}
	_ = os.Remove(s.taskAttachmentsDir(a.TaskID)) // only if now empty
	return a, nil
}

// restoreAttachments puts back attachment rows a restored task had, as long
// as their files are still there.
func (s *Store) restoreAttachments(ctx context.Context, original model.Task) error {
	if len(original.Attachments) == 0 {
		return nil
	}
	_ = os.Remove(filepath.Join(s.taskAttachmentsDir(original.ID), deletedMarker))
	for _, a := range original.Attachments {
		if _, err := os.Stat(a.Path); err != nil {
			continue
		}
		rel, err := filepath.Rel(s.attachDir, a.Path)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO attachments(id, task_id, name, path, size, mime, created_at) VALUES (?,?,?,?,?,?,?)`,
			a.ID, original.ID, a.Name, filepath.ToSlash(rel), a.Size, a.Mime, timeString(a.CreatedAt)); err != nil {
			return err
		}
	}
	return nil
}

// markAttachmentsDeleted flags a deleted task's files for removal once
// undo is no longer likely.
func (s *Store) markAttachmentsDeleted(taskID int64) {
	dir := s.taskAttachmentsDir(taskID)
	if _, err := os.Stat(dir); err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, deletedMarker), []byte(timeString(now())), 0o644)
}

// pruneAttachments removes the files of tasks that no longer exist: right
// away if nothing marked them deleted, else after deletedGrace.
func (s *Store) pruneAttachments(ctx context.Context) {
	entries, err := os.ReadDir(s.attachDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		id, err := strconv.ParseInt(e.Name(), 10, 64)
		if err != nil || !e.IsDir() {
			continue
		}
		if s.taskExists(ctx, id) == nil {
			continue
		}
		dir := filepath.Join(s.attachDir, e.Name())
		if info, err := os.Stat(filepath.Join(dir, deletedMarker)); err == nil && time.Since(info.ModTime()) < deletedGrace {
			continue
		}
		_ = os.RemoveAll(dir)
	}
}

func cleanFileName(name string) string {
	name = filepath.Base(strings.TrimSpace(strings.ReplaceAll(name, "\\", "/")))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." || name == deletedMarker {
		name = "file"
	}
	return name
}

// createUnique creates name in dir, adding " (2)", " (3)"… before the
// extension if a file by that name is already there.
func createUnique(dir, name string) (*os.File, string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	candidate := name
	for i := 2; ; i++ {
		f, err := os.OpenFile(filepath.Join(dir, candidate), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return f, candidate, nil
		}
		if !errors.Is(err, os.ErrExist) || i > 1000 {
			return nil, "", err
		}
		candidate = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
}

// detectMime works out a file's type from its extension and content.
func detectMime(path string) string {
	byExt := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if i := strings.IndexByte(byExt, ';'); i >= 0 {
		byExt = byExt[:i]
	}
	var sniffed string
	if f, err := os.Open(path); err == nil {
		buf := make([]byte, 512)
		n, _ := io.ReadFull(f, buf)
		_ = f.Close()
		sniffed = http.DetectContentType(buf[:n])
		if i := strings.IndexByte(sniffed, ';'); i >= 0 {
			sniffed = sniffed[:i]
		}
	}
	probe := model.Attachment{Mime: byExt}
	switch {
	case strings.HasPrefix(byExt, "image/"):
		return byExt
	case strings.HasPrefix(sniffed, "text/"):
		// Source files: .ts is "video/mp2t" by extension but text inside.
		if probe.IsText() {
			return byExt
		}
		return "text/plain"
	case byExt != "":
		return byExt
	case sniffed != "":
		return sniffed
	}
	return "application/octet-stream"
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	return path
}
