// Package paths defines the per-user model location shared by the Windows
// launcher and desktop. Model discovery does not consult developer overrides.
package paths

import (
	"errors"
	"os"
	"path/filepath"
)

func Models() (string, error) {
	root := os.Getenv("APPDATA")
	if !filepath.IsAbs(root) {
		return "", errors.New("APPDATA must identify the user's absolute Roaming AppData directory")
	}
	return filepath.Join(root, "Snap-Voxt", "models"), nil
}
