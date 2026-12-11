package gui

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/fadyelgendy/tickbox/internal/update"
)

// UpdateInfo describes a newer release the window can install.
type UpdateInfo struct {
	Current string `json:"current"`
	Version string `json:"version"`
	URL     string `json:"url"`
	Notes   string `json:"notes"`
}

// updates holds the release found by the last check, which InstallUpdate
// installs.
type updates struct {
	mu      sync.Mutex
	release *update.Release
}

// CheckForUpdate looks for a release newer than this one. It returns nil
// when there is none, when the user skipped it, or for development builds.
func (s *Service) CheckForUpdate() (*UpdateInfo, error) {
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	release, err := update.Check(c, s.version)
	if err != nil || release == nil {
		return nil, err
	}
	s.updates.mu.Lock()
	s.updates.release = release
	s.updates.mu.Unlock()
	return &UpdateInfo{Current: s.version, Version: release.Version, URL: release.URL, Notes: release.Notes}, nil
}

// InstallUpdate downloads the release found by CheckForUpdate and puts it
// in place of this program. RestartApp then starts the new version.
func (s *Service) InstallUpdate() (string, error) {
	s.updates.mu.Lock()
	release := s.updates.release
	s.updates.mu.Unlock()
	if release == nil {
		return "", errors.New("no update to install; check again later")
	}
	c, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := update.Apply(c, release, update.Desktop); err != nil {
		return "", err
	}
	return "✓ Updated to v" + release.Version, nil
}

// SkipUpdate stops the update prompt for version until a later release.
func (s *Service) SkipUpdate(version string) error {
	return update.Skip(version)
}
