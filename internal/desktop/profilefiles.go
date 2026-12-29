package desktop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	maxProfileSize = 1 << 20

	profileFileMode os.FileMode = 0o600
)

var (
	errFileTooLarge = errors.New("the file is too large for a profile")

	_ profileFiles = nativeProfileFiles{}
)

type (
	// profileFiles answers an empty path when the user closes the dialog, because that is not a failure.
	profileFiles interface {
		ChooseImport() (string, error)
		ChooseExport(filename string) (string, error)
	}

	nativeProfileFiles struct{}
)

func (nativeProfileFiles) ChooseImport() (string, error) {
	app := application.Get()
	dialog := app.Dialog.OpenFile().AddFilter("Profile", "*.json")
	if window, ok := app.Window.GetByName(settingsWindow); ok {
		dialog.AttachToWindow(window)
	}
	return dialog.PromptForSingleSelection()
}

func (nativeProfileFiles) ChooseExport(filename string) (string, error) {
	app := application.Get()
	dialog := app.Dialog.SaveFile().AddFilter("Profile", "*.json").SetFilename(filename)
	if window, ok := app.Window.GetByName(settingsWindow); ok {
		dialog.AttachToWindow(window)
	}
	return dialog.PromptForSingleSelection()
}

func readProfileFile(path string) ([]byte, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("opening the profile file: %w", err)
	}
	defer func() {
		_ = file.Close()
	}()
	content, err := io.ReadAll(io.LimitReader(file, maxProfileSize+1))
	if err != nil {
		return nil, fmt.Errorf("reading the profile file: %w", err)
	}
	if len(content) > maxProfileSize {
		return nil, fmt.Errorf("reading the profile file: %w", errFileTooLarge)
	}
	return content, nil
}

// writeProfileFile replaces the file in one step, so a failed export leaves the previous one whole.
func writeProfileFile(path string, content []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".profile-*")
	if err != nil {
		return fmt.Errorf("creating the profile file: %w", err)
	}
	_, writeErr := temporary.Write(content)
	err = errors.Join(writeErr, temporary.Chmod(profileFileMode), temporary.Close())
	if err == nil {
		err = os.Rename(temporary.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("writing the profile file: %w", errors.Join(err, os.Remove(temporary.Name())))
	}
	return nil
}

func profileFilename(name string) string {
	safe := strings.NewReplacer("/", "-", ":", "-").Replace(name)
	return strings.TrimLeft(safe, ".") + ".json"
}
