package dotsmiles

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
)

func (a *App) RenderFile(srcPath string, data map[string]any, useTmpl bool) ([]byte, error) {
	content, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}

	if !useTmpl {
		return content, nil
	}

	tmpl, err := template.New(filepath.Base(srcPath)).Option("missingkey=error").Parse(string(content))
	if err != nil {
		return nil, fmt.Errorf("template parse: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("template exec: %w", err)
	}

	return buf.Bytes(), nil
}

func (a *App) ApplyFile(f *FileEntry, data map[string]any) (bool, error) {
	srcPath := filepath.Join(a.DotfilesDir, f.Src)
	dstPath := a.ExpandPath(f.Dst)

	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return false, fmt.Errorf("source missing: %w", err)
	}

	rendered, err := a.RenderFile(srcPath, data, f.Template)
	if err != nil {
		return false, err
	}

	// Check if dst is a symlink or resolves into the dotfiles repo.
	symlinkRemoved := false
	if linfo, err := os.Lstat(dstPath); err == nil {
		if linfo.Mode()&os.ModeSymlink != 0 {
			// Case 1: dst is itself a symlink — remove it so we write a real file.
			if !a.DryRun {
				if err := os.Remove(dstPath); err != nil {
					return false, err
				}
				symlinkRemoved = true
			}
		} else {
			// Case 2: dst is a regular file but might live under a symlinked parent.
			realDst, _ := filepath.EvalSymlinks(dstPath)
			realDotfiles, _ := filepath.EvalSymlinks(a.DotfilesDir)
			if realDst != "" && realDotfiles != "" && strings.HasPrefix(realDst, realDotfiles+"/") {
				return false, fmt.Errorf("%s resolves into %s via a symlinked directory — replace the directory symlink with a real directory first", f.Dst, a.CollapsePath(a.DotfilesDir))
			}
		}
	}

	if !symlinkRemoved {
		existing, err := os.ReadFile(dstPath)
		if err == nil && bytes.Equal(existing, rendered) {
			fmt.Printf("unchanged: %s\n", f.Dst)
			return false, nil
		}
	}

	if a.DryRun {
		fmt.Printf("changed: %s (dry run)\n", f.Dst)
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return false, err
	}

	if err := os.WriteFile(dstPath, rendered, srcInfo.Mode()); err != nil {
		return false, err
	}

	f.Hash = HashContent(rendered)
	fmt.Printf("applied: %s\n", f.Dst)
	return true, nil
}
