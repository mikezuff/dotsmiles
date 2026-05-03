package dotsmiles

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

func (a *App) DiffFile(f *FileEntry, data map[string]any) error {
	srcPath := filepath.Join(a.DotfilesDir, f.Src)
	dstPath := a.ExpandPath(f.Dst)

	rendered, err := a.RenderFile(srcPath, data, f.Template)
	if err != nil {
		return err
	}

	installed, err := os.ReadFile(dstPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("warning: %s does not exist, skipping\n", dstPath)
			return nil
		}
		return err
	}

	if bytes.Equal(rendered, installed) {
		return nil
	}

	a.Reconciler.ShowDiff(rendered, dstPath, f.Src)
	return nil
}
