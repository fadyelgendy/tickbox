package gui

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/openfile"
)

// attachTimeout allows for copying large files.
const attachTimeout = 2 * time.Minute

// Limits on what a preview sends to the window.
const (
	previewTextBytes  = 256 * 1024
	previewImageBytes = 20 << 20
)

// openFile opens a file with the system's default app; replaced in tests.
var openFile = openfile.Open

// AttachFiles copies files into tickbox and attaches them to the task.
func (s *Service) AttachFiles(taskID int64, paths []string) (string, error) {
	c, cancel := context.WithTimeout(context.Background(), attachTimeout)
	defer cancel()
	var names, errs []string
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		att, err := s.db.AddAttachment(c, taskID, p)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		names = append(names, att.Name)
	}
	return attachedMessage(names, errs)
}

// AttachData attaches a file dropped on the window, sent as base64.
func (s *Service) AttachData(taskID int64, name, data string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", fmt.Errorf("couldn't read %s: %w", name, err)
	}
	c, cancel := context.WithTimeout(context.Background(), attachTimeout)
	defer cancel()
	att, err := s.db.AddAttachmentData(c, taskID, name, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	return "✓ Attached " + att.Name, nil
}

func attachedMessage(names, errs []string) (string, error) {
	if len(errs) > 0 {
		msg := strings.Join(errs, "; ")
		if len(names) > 0 {
			msg = fmt.Sprintf("Attached %d, but %s", len(names), msg)
		}
		return "", errors.New(msg)
	}
	switch len(names) {
	case 0:
		return "", nil
	case 1:
		return "✓ Attached " + names[0], nil
	}
	return fmt.Sprintf("✓ Attached %d files", len(names)), nil
}

// RemoveAttachment detaches a file from its task and deletes tickbox's copy.
func (s *Service) RemoveAttachment(id int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	att, err := s.db.RemoveAttachment(c, id)
	if err != nil {
		return "", err
	}
	return "✓ Removed " + att.Name, nil
}

// OpenAttachment opens a file with the system's default app.
func (s *Service) OpenAttachment(id int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	att, err := s.db.Attachment(c, id)
	if err != nil {
		return "", err
	}
	if err := openFile(att.Path); err != nil {
		return "", fmt.Errorf("couldn't open %s: %w", att.Name, err)
	}
	return "↗ Opened " + att.Name, nil
}

// Preview is what the window shows for an attachment: a picture as a data
// URL, the start of a text file, or neither.
type Preview struct {
	Attachment model.Attachment `json:"attachment"`
	Kind       string           `json:"kind"` // image, text or other
	DataURL    string           `json:"dataUrl,omitempty"`
	Text       string           `json:"text,omitempty"`
	Truncated  bool             `json:"truncated"`
	Note       string           `json:"note,omitempty"`
}

// AttachmentPreview loads an attachment for previewing in the window.
func (s *Service) AttachmentPreview(id int64) (Preview, error) {
	c, cancel := ctx()
	defer cancel()
	att, err := s.db.Attachment(c, id)
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Attachment: att, Kind: "other"}
	switch {
	case att.IsImage():
		if att.Size > previewImageBytes {
			p.Note = "Too large to preview here; open it instead."
			return p, nil
		}
		data, err := os.ReadFile(att.Path)
		if err != nil {
			return p, err
		}
		p.Kind = "image"
		p.DataURL = "data:" + att.Mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	case att.IsText():
		f, err := os.Open(att.Path)
		if err != nil {
			return p, err
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, previewTextBytes))
		if err != nil {
			return p, err
		}
		p.Kind = "text"
		p.Text = strings.ToValidUTF8(string(data), "�")
		p.Truncated = att.Size > int64(len(data))
	default:
		p.Note = "No preview for this kind of file; open it with its app."
	}
	return p, nil
}
