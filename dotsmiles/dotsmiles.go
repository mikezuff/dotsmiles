package dotsmiles

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// App holds configuration for dotsmiles operations.
type App struct {
	HomeDir     string
	DotfilesDir string
	DryRun      bool
	Reconciler  Reconciler
}

// Reconciler handles interactive operations during save.
type Reconciler interface {
	// Reconcile opens an interactive diff editor for installed vs template.
	Reconcile(installedPath, templatePath string) error

	// ShowDiff displays a diff between rendered content and the installed file.
	ShowDiff(rendered []byte, dstPath, srcName string)

	// PromptApply asks whether to apply rendered content to the destination.
	PromptApply(dstPath string) bool

	// PromptUntracked asks what to do with an untracked file in a tracked directory.
	// Returns action ("t"rack, "i"gnore, "s"kip) and optional ignore pattern.
	PromptUntracked(path string) (action, ignorePattern string)
}

// ExpandPath resolves ~/... to $HOME/...
func (a *App) ExpandPath(p string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(a.HomeDir, p[2:])
	}
	return p
}

// CollapsePath replaces $HOME prefix with ~/
func (a *App) CollapsePath(p string) string {
	if strings.HasPrefix(p, a.HomeDir+"/") {
		return "~/" + p[len(a.HomeDir)+1:]
	}
	return p
}

// SameFile reports whether two paths resolve to the same file (by inode).
// Returns false if either path cannot be stat'd.
func SameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return false
	}
	return os.SameFile(infoA, infoB)
}

// repoRelPath computes the repo-relative src path for a file being added.
// For files under HomeDir, preserves directory structure with leading dots
// stripped from the first path component: ~/.config/foo → group/config/foo.
// For files outside HomeDir, uses just the basename with leading dot stripped.
func (a *App) repoRelPath(absPath, group string) string {
	if strings.HasPrefix(absPath, a.HomeDir+"/") {
		rel, _ := filepath.Rel(a.HomeDir, absPath)
		parts := strings.SplitN(rel, string(filepath.Separator), 2)
		parts[0] = strings.TrimPrefix(parts[0], ".")
		return filepath.Join(group, strings.Join(parts, string(filepath.Separator)))
	}
	basename := strings.TrimPrefix(filepath.Base(absPath), ".")
	return filepath.Join(group, basename)
}

func HashContent(data []byte) string {
	h := sha256.Sum256(data)
	return fmt.Sprintf("sha256:%x", h)
}

// MatchIgnore checks whether a relative path matches any ignore pattern.
// Supports: glob against basename (*.log), glob against relpath, plain prefix for dirs.
func MatchIgnore(patterns []string, relPath string) bool {
	base := filepath.Base(relPath)
	for _, pattern := range patterns {
		if matched, _ := filepath.Match(pattern, base); matched {
			return true
		}
		if matched, _ := filepath.Match(pattern, relPath); matched {
			return true
		}
		if !strings.ContainsAny(pattern, "*?[") {
			if strings.HasPrefix(relPath, pattern+"/") || relPath == pattern {
				return true
			}
		}
	}
	return false
}
