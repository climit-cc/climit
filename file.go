package climit

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SaveFile atomically replaces a session or settings file.
func SaveFile(path string, data []byte) error {
	return saveFileMode(path, data, 0o600)
}

func saveFileMode(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".save-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// IgnoreSessionFiles adds local session paths to the Git exclude file.
func IgnoreSessionFiles(patterns []string) error {
	path, err := exec.Command("git", "rev-parse", "--git-path", "info/exclude").Output()
	if err != nil {
		return nil
	}
	name := strings.TrimSpace(string(path))
	data, err := os.ReadFile(name)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	text := string(data)
	for _, pattern := range patterns {
		if !strings.Contains("\n"+text, "\n"+pattern+"\n") {
			text += "\n" + pattern + "\n"
		}
	}
	if text == string(data) {
		return nil
	}
	if err = os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	return os.WriteFile(name, []byte(text), 0o600)
}

// EditorFile prepares a temporary file for an external editor.
// The caller removes the returned path when editing finishes.
func EditorFile(pattern, text string) (string, error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	_, err = file.WriteString(text)
	if err = errors.Join(err, file.Close()); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

// MigrateSession imports a configured legacy file or directory on first use.
// A directory is retained as a backup after combining its settings and input.
func (d Definition) MigrateSession(combine func(settings, input []byte) ([]byte, error)) error {
	legacy := d.LegacySession
	if legacy.Path == "" {
		return nil
	}
	if _, err := os.Stat(d.SessionFile); err == nil || !os.IsNotExist(err) {
		return err
	}
	info, err := os.Stat(legacy.Path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return os.Rename(legacy.Path, d.SessionFile)
	}
	// A user's template directory is distinct from a working session.
	if home, err := os.UserHomeDir(); err == nil {
		if cwd, err := os.Getwd(); err == nil && filepath.Clean(home) == cwd {
			return nil
		}
	}
	settings, err := os.ReadFile(filepath.Join(legacy.Path, legacy.Settings))
	if err != nil {
		return err
	}
	input, err := os.ReadFile(filepath.Join(legacy.Path, legacy.Input))
	if err != nil {
		return err
	}
	data, err := combine(settings, input)
	if err != nil {
		return err
	}
	base := legacy.Path + ".backup"
	backup := base
	for n := 1; ; n++ {
		_, err := os.Lstat(backup)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return err
		}
		backup = fmt.Sprintf("%s.%d", base, n)
	}
	if err := os.Rename(legacy.Path, backup); err != nil {
		return err
	}
	if err := SaveFile(d.SessionFile, data); err != nil {
		return errors.Join(err, os.Rename(backup, legacy.Path))
	}
	return nil
}
