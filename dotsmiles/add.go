package dotsmiles

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) AddPath(db *DB, path, group string, tmpl bool) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}

	// Check if symlink pointing into dotfiles repo
	if linkTarget, err := os.Readlink(absPath); err == nil {
		if !filepath.IsAbs(linkTarget) {
			linkTarget = filepath.Join(filepath.Dir(absPath), linkTarget)
		}
		// Resolve both paths fully to handle /var -> /private/var etc.
		realTarget, _ := filepath.EvalSymlinks(linkTarget)
		realDotfiles, _ := filepath.EvalSymlinks(a.DotfilesDir)
		if strings.HasPrefix(realTarget, realDotfiles+"/") {
			return a.addSymlink(db, absPath, realTarget, realDotfiles, tmpl)
		}
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}

	if info.IsDir() {
		return a.addDir(db, absPath, group, tmpl)
	}
	return a.addFile(db, absPath, group, tmpl)
}

func (a *App) addSymlink(db *DB, symlinkPath, targetPath, realDotfiles string, tmpl bool) error {
	src, err := filepath.Rel(realDotfiles, targetPath)
	if err != nil {
		return err
	}
	dst := a.CollapsePath(symlinkPath)

	content, err := os.ReadFile(targetPath)
	if err != nil {
		return err
	}

	info, err := os.Stat(targetPath)
	if err != nil {
		return err
	}

	fmt.Printf("import symlink %s -> repo:%s\n", dst, src)

	if !a.DryRun {
		if err := os.Remove(symlinkPath); err != nil {
			return err
		}
		if err := os.WriteFile(symlinkPath, content, info.Mode()); err != nil {
			return err
		}
	}

	// Derive group from first path component of the repo-relative src
	group := strings.SplitN(src, string(filepath.Separator), 2)[0]

	hash := HashContent(content)
	if oldSrc := db.AddOrUpdateFile(src, dst, hash, group, tmpl); oldSrc != "" {
		fmt.Printf("warning: %s was previously at repo:%s (old repo file not removed)\n", dst, oldSrc)
	}
	fmt.Printf("tracked %s -> repo:%s\n", dst, src)
	return nil
}

func (a *App) addDir(db *DB, absPath, group string, tmpl bool) error {
	dst := a.CollapsePath(absPath)

	if db.FindDir(dst) == nil {
		db.Dirs = append(db.Dirs, DirEntry{
			Group: group,
			Dst:   dst,
		})
	}
	fmt.Printf("tracking directory %s as group %q\n", dst, group)

	return filepath.WalkDir(absPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		rel, _ := filepath.Rel(absPath, path)
		src := filepath.Join(group, rel)
		fileDst := a.CollapsePath(path)

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		info, err := os.Stat(path)
		if err != nil {
			return err
		}

		repoPath := filepath.Join(a.DotfilesDir, src)
		if SameFile(path, repoPath) {
			return fmt.Errorf("%s resolves to repo path %s — source is likely under a symlink into .dotfiles, clean up the symlink first", path, repoPath)
		}
		if existing, err := os.ReadFile(repoPath); err == nil && !bytes.Equal(existing, content) {
			if db.FindFile(fileDst) == nil {
				return fmt.Errorf("repo:%s already exists with different content — remove it or use a different group", src)
			}
		}
		if !a.DryRun {
			if err := os.MkdirAll(filepath.Dir(repoPath), 0755); err != nil {
				return err
			}
			if err := os.WriteFile(repoPath, content, info.Mode()); err != nil {
				return err
			}
		}

		hash := HashContent(content)
		if oldSrc := db.AddOrUpdateFile(src, fileDst, hash, group, tmpl); oldSrc != "" {
			fmt.Printf("warning: %s was previously at repo:%s (old repo file not removed)\n", fileDst, oldSrc)
		}
		fmt.Printf("  tracked %s -> repo:%s\n", fileDst, src)
		return nil
	})
}

func (a *App) addFile(db *DB, absPath, group string, tmpl bool) error {
	dst := a.CollapsePath(absPath)

	src := a.repoRelPath(absPath, group)

	if existing := db.FindFileBySrc(src); existing != nil && existing.Dst != dst {
		return fmt.Errorf("repo:%s is already used by %s — use a different group", src, existing.Dst)
	}

	content, err := os.ReadFile(absPath)
	if err != nil {
		return err
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}

	repoPath := filepath.Join(a.DotfilesDir, src)
	if SameFile(absPath, repoPath) {
		return fmt.Errorf("%s resolves to repo path %s — source is likely under a symlink into .dotfiles, clean up the symlink first", absPath, repoPath)
	}
	if existing, err := os.ReadFile(repoPath); err == nil && !bytes.Equal(existing, content) {
		if db.FindFile(dst) == nil {
			return fmt.Errorf("repo:%s already exists with different content — remove it or use a different group", src)
		}
	}
	if !a.DryRun {
		if err := os.MkdirAll(filepath.Dir(repoPath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(repoPath, content, info.Mode()); err != nil {
			return err
		}
	}

	hash := HashContent(content)
	if oldSrc := db.AddOrUpdateFile(src, dst, hash, group, tmpl); oldSrc != "" {
		fmt.Printf("warning: %s was previously at repo:%s (old repo file not removed)\n", dst, oldSrc)
	}
	fmt.Printf("tracked %s -> repo:%s\n", dst, src)
	return nil
}
