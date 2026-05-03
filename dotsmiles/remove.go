package dotsmiles

import (
	"fmt"
	"path/filepath"
)

// Remove untracks a file. It does not delete the repo copy or the installed file.
func (a *App) Remove(db *DB, path string) error {
	// Try as-is first (already collapsed, e.g. "~/.bashrc")
	dst := path
	if db.RemoveFile(dst) {
		fmt.Printf("untracked %s\n", dst)
		return nil
	}

	// Try collapsing an absolute path
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dst = a.CollapsePath(absPath)
	if db.RemoveFile(dst) {
		fmt.Printf("untracked %s\n", dst)
		return nil
	}

	return fmt.Errorf("not tracked: %s", path)
}
