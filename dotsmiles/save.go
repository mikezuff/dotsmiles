package dotsmiles

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) SaveFile(f *FileEntry, data map[string]any) (bool, error) {
	srcPath := filepath.Join(a.DotfilesDir, f.Src)
	dstPath := a.ExpandPath(f.Dst)

	srcRaw, err := os.ReadFile(srcPath)
	if err != nil {
		return false, err
	}

	rendered, err := a.RenderFile(srcPath, data, f.Template)
	if err != nil {
		return false, err
	}

	installed, err := os.ReadFile(dstPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("warning: %s does not exist, skipping\n", dstPath)
			return false, nil
		}
		return false, err
	}

	if bytes.Equal(rendered, installed) {
		return false, nil
	}

	hasTemplating := f.Template && bytes.Contains(srcRaw, []byte("{{"))

	fmt.Printf("differs: %s\n", dstPath)

	if a.DryRun {
		a.Reconciler.ShowDiff(rendered, dstPath, f.Src)
		return false, nil
	}

	if !hasTemplating {
		// No template tags — just pull the installed version into the repo.
		info, err := os.Stat(dstPath)
		if err != nil {
			return false, err
		}
		if err := os.WriteFile(srcPath, installed, info.Mode()); err != nil {
			return false, err
		}
		f.Hash = HashContent(installed)
		fmt.Printf("saved: %s\n", f.Src)
		return true, nil
	}

	// Open interactive diff for reconciliation
	if err := a.Reconciler.Reconcile(dstPath, srcPath); err != nil {
		return false, fmt.Errorf("reconcile: %w", err)
	}

	// Re-render after possible template edit
	rendered, err = a.RenderFile(srcPath, data, f.Template)
	if err != nil {
		return false, err
	}

	// Re-read installed (user may have edited it too)
	installed, err = os.ReadFile(dstPath)
	if err != nil {
		return false, err
	}

	if bytes.Equal(rendered, installed) {
		f.Hash = HashContent(rendered)
		fmt.Printf("reconciled: %s\n", f.Src)
		return true, nil
	}

	// Still different — show diff and prompt
	a.Reconciler.ShowDiff(rendered, dstPath, f.Src)
	if a.Reconciler.PromptApply(dstPath) {
		srcInfo, err := os.Stat(srcPath)
		if err != nil {
			return false, err
		}
		if err := os.WriteFile(dstPath, rendered, srcInfo.Mode()); err != nil {
			return false, err
		}
		f.Hash = HashContent(rendered)
		fmt.Printf("applied: %s\n", dstPath)
		return true, nil
	}

	return false, nil
}

func (a *App) SaveDir(db *DB, d *DirEntry) (bool, error) {
	dstPath := a.ExpandPath(d.Dst)
	changed := false

	tracked := make(map[string]bool)
	for _, f := range db.Files {
		expanded := a.ExpandPath(f.Dst)
		if strings.HasPrefix(expanded, dstPath+"/") {
			tracked[expanded] = true
		}
	}

	err := filepath.WalkDir(dstPath, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if tracked[path] {
			return nil
		}

		rel, _ := filepath.Rel(dstPath, path)
		if MatchIgnore(d.Ignore, rel) {
			return nil
		}

		collapsedPath := a.CollapsePath(path)
		fmt.Printf("untracked: %s\n", collapsedPath)

		if a.DryRun {
			return nil
		}

		action, ignorePattern := a.Reconciler.PromptUntracked(collapsedPath)
		switch action {
		case "t":
			src := filepath.Join(d.Group, rel)
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			repoPath := filepath.Join(a.DotfilesDir, src)
			if err := os.MkdirAll(filepath.Dir(repoPath), 0755); err != nil {
				return err
			}
			if err := os.WriteFile(repoPath, content, info.Mode()); err != nil {
				return err
			}
			hash := HashContent(content)
			db.Files = append(db.Files, FileEntry{
				Src:      src,
				Dst:      collapsedPath,
				Hash:     hash,
				Template: true,
				Group:    d.Group,
			})
			fmt.Printf("  tracked %s -> repo:%s\n", collapsedPath, src)
			changed = true
		case "i":
			d.Ignore = append(d.Ignore, ignorePattern)
			fmt.Printf("  ignoring %s\n", ignorePattern)
			changed = true
		}
		return nil
	})

	return changed, err
}
