package dotsmiles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mockReconciler is a no-op reconciler for testing.
type mockReconciler struct{}

func (m *mockReconciler) Reconcile(installed, template string) error        { return nil }
func (m *mockReconciler) ShowDiff(rendered []byte, dstPath, srcName string) {}
func (m *mockReconciler) PromptApply(dstPath string) bool                   { return false }
func (m *mockReconciler) PromptUntracked(path string) (string, string)      { return "s", "" }

func setupTest(t *testing.T) (*App, string, string) {
	t.Helper()
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	dotfiles := filepath.Join(dir, "dotfiles")
	configDir := filepath.Join(home, ".local", "dotsmiles")

	for _, d := range []string{home, dotfiles, configDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	app := &App{
		HomeDir:     home,
		DotfilesDir: dotfiles,
		DryRun:      false,
		Reconciler:  &mockReconciler{},
	}

	return app, home, dotfiles
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeConfig(t *testing.T, home, yaml string) {
	t.Helper()
	writeFile(t, filepath.Join(home, ".local", "dotsmiles", "config.yaml"), yaml)
}

// --- Path helpers ---

func TestExpandCollapsePath(t *testing.T) {
	app := &App{HomeDir: "/Users/testuser"}

	tests := []struct {
		input, expanded, collapsed string
	}{
		{"~/.bashrc", "/Users/testuser/.bashrc", "~/.bashrc"},
		{"/etc/hosts", "/etc/hosts", "/etc/hosts"},
		{"~/config/foo", "/Users/testuser/config/foo", "~/config/foo"},
	}
	for _, tt := range tests {
		if got := app.ExpandPath(tt.input); got != tt.expanded {
			t.Errorf("ExpandPath(%q) = %q, want %q", tt.input, got, tt.expanded)
		}
		if got := app.CollapsePath(tt.expanded); got != tt.collapsed {
			t.Errorf("CollapsePath(%q) = %q, want %q", tt.expanded, got, tt.collapsed)
		}
	}
}

func TestMatchIgnore(t *testing.T) {
	tests := []struct {
		patterns []string
		relPath  string
		want     bool
	}{
		{[]string{"*.log"}, "app.log", true},
		{[]string{"*.log"}, "sub/app.log", true},
		{[]string{"*.log"}, "app.txt", false},
		{[]string{"swap"}, "swap/foo.swp", true},
		{[]string{"swap"}, "swap", true},
		{[]string{"swap"}, "noswap", false},
		{[]string{"dir/*"}, "dir/file.txt", true},
		{[]string{"dir/*"}, "dir/sub/file.txt", false},
	}
	for _, tt := range tests {
		got := MatchIgnore(tt.patterns, tt.relPath)
		if got != tt.want {
			t.Errorf("MatchIgnore(%v, %q) = %v, want %v", tt.patterns, tt.relPath, got, tt.want)
		}
	}
}

func TestRepoRelPath(t *testing.T) {
	app := &App{HomeDir: "/home/user"}

	tests := []struct {
		absPath, group, want string
	}{
		{"/home/user/.bashrc", "bash", "bash/bashrc"},
		{"/home/user/.config/fish/config.fish", "fish", "fish/config/fish/config.fish"},
		{"/home/user/.config/starship.toml", "starship", "starship/config/starship.toml"},
		{"/etc/hosts", "sys", "sys/hosts"},
	}
	for _, tt := range tests {
		got := app.repoRelPath(tt.absPath, tt.group)
		if got != tt.want {
			t.Errorf("repoRelPath(%q, %q) = %q, want %q", tt.absPath, tt.group, got, tt.want)
		}
	}
}

// --- DB tests ---

func TestLoadSaveDB(t *testing.T) {
	app, _, _ := setupTest(t)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "sha256:abc", Template: true},
		},
	}
	if err := app.SaveDB(db); err != nil {
		t.Fatal(err)
	}

	loaded, err := app.LoadDB()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(loaded.Files))
	}
	if loaded.Files[0].Src != "bash/bashrc" {
		t.Errorf("src = %q, want %q", loaded.Files[0].Src, "bash/bashrc")
	}
}

func TestLoadDBMissing(t *testing.T) {
	app, _, _ := setupTest(t)

	db, err := app.LoadDB()
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Files) != 0 || len(db.Dirs) != 0 {
		t.Errorf("expected empty db, got %+v", db)
	}
}

// --- Add tests ---

func TestAddSingleFile(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	writeFile(t, filepath.Join(home, ".bashrc"), "export PATH=/usr/bin")

	db := &DB{}
	err := app.AddPath(db, filepath.Join(home, ".bashrc"), "bash", true)
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file entry, got %d", len(db.Files))
	}
	f := db.Files[0]
	if f.Src != "bash/bashrc" {
		t.Errorf("src = %q, want %q", f.Src, "bash/bashrc")
	}
	if f.Dst != "~/.bashrc" {
		t.Errorf("dst = %q, want %q", f.Dst, "~/.bashrc")
	}
	if !f.Template {
		t.Error("expected template=true")
	}
	if f.Group != "bash" {
		t.Errorf("group = %q, want %q", f.Group, "bash")
	}

	repoContent := readFile(t, filepath.Join(dotfiles, "bash", "bashrc"))
	if repoContent != "export PATH=/usr/bin" {
		t.Errorf("repo content = %q", repoContent)
	}
}

func TestAddSingleFileNoTemplate(t *testing.T) {
	app, home, _ := setupTest(t)

	writeFile(t, filepath.Join(home, ".gitconfig"), "[user]\n\tname = test")

	db := &DB{}
	err := app.AddPath(db, filepath.Join(home, ".gitconfig"), "git", false)
	if err != nil {
		t.Fatal(err)
	}

	if db.Files[0].Template {
		t.Error("expected template=false")
	}
}

func TestAddDirectory(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	nvimDir := filepath.Join(home, ".config", "nvim")
	writeFile(t, filepath.Join(nvimDir, "init.lua"), "vim.opt.number = true")
	writeFile(t, filepath.Join(nvimDir, "lua", "plugins.lua"), "return {}")

	db := &DB{}
	err := app.AddPath(db, nvimDir, "nvim", true)
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Dirs) != 1 {
		t.Fatalf("expected 1 dir entry, got %d", len(db.Dirs))
	}
	if db.Dirs[0].Group != "nvim" || db.Dirs[0].Dst != "~/.config/nvim" {
		t.Errorf("dir entry = %+v", db.Dirs[0])
	}

	if len(db.Files) != 2 {
		t.Fatalf("expected 2 file entries, got %d", len(db.Files))
	}
	for _, f := range db.Files {
		if f.Group != "nvim" {
			t.Errorf("file %s: group = %q, want %q", f.Src, f.Group, "nvim")
		}
	}

	if readFile(t, filepath.Join(dotfiles, "nvim", "init.lua")) != "vim.opt.number = true" {
		t.Error("init.lua not copied correctly")
	}
	if readFile(t, filepath.Join(dotfiles, "nvim", "lua", "plugins.lua")) != "return {}" {
		t.Error("plugins.lua not copied correctly")
	}
}

func TestAddSymlinkIntoDotfiles(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "repo content")

	symlinkPath := filepath.Join(home, ".bashrc")
	os.Symlink(filepath.Join(dotfiles, "bash", "bashrc"), symlinkPath)

	db := &DB{}
	err := app.AddPath(db, symlinkPath, "home", true)
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file entry, got %d", len(db.Files))
	}
	f := db.Files[0]
	if f.Src != "bash/bashrc" {
		t.Errorf("src = %q, want %q", f.Src, "bash/bashrc")
	}
	if f.Group != "bash" {
		t.Errorf("group = %q, want %q", f.Group, "bash")
	}

	info, err := os.Lstat(symlinkPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Error("symlink was not replaced with real file")
	}
	if readFile(t, symlinkPath) != "repo content" {
		t.Error("file content incorrect after symlink replacement")
	}
}

func TestAddDryRun(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	app.DryRun = true

	writeFile(t, filepath.Join(home, ".bashrc"), "content")

	db := &DB{}
	err := app.AddPath(db, filepath.Join(home, ".bashrc"), "bash", true)
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file entry, got %d", len(db.Files))
	}

	if _, err := os.Stat(filepath.Join(dotfiles, "bash", "bashrc")); !os.IsNotExist(err) {
		t.Error("repo file should not exist in dry run")
	}
}

func TestAddUpdatesExisting(t *testing.T) {
	app, home, _ := setupTest(t)

	writeFile(t, filepath.Join(home, ".bashrc"), "version 1")

	db := &DB{}
	app.AddPath(db, filepath.Join(home, ".bashrc"), "bash", true)

	writeFile(t, filepath.Join(home, ".bashrc"), "version 2")
	app.AddPath(db, filepath.Join(home, ".bashrc"), "bash", true)

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file entry (updated), got %d", len(db.Files))
	}
}

func TestAddRefusesSameFile(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	// If the source resolves to the same file as the repo destination
	// (e.g. source is under a symlinked directory pointing into .dotfiles),
	// add should refuse with an error.
	//
	// Set up: dotfiles/grp/bashrc exists. Symlink ~/grp -> dotfiles/grp.
	// Adding ~/grp/bashrc with --group grp gives src=grp/grp/bashrc,
	// but we can trigger SameFile by making the group match the structure:
	// symlink ~/.bashrc-dir -> dotfiles/bash, add ~/.bashrc-dir/bashrc with group bash
	// src = bash/bashrc-dir/bashrc, repo = dotfiles/bash/bashrc-dir/bashrc — different.
	//
	// Simplest trigger: file outside home so src = group/basename.
	// Create dotfiles/ext/hosts, symlink /tmp/test-hosts -> dotfiles/ext/hosts,
	// then add that symlink... but that triggers the symlink-into-dotfiles path.
	//
	// Use a hardlink instead to get same inode without symlink detection.
	repoFile := filepath.Join(dotfiles, "bash", "bashrc")
	writeFile(t, repoFile, "original content")

	// Create ~/.bashrc as a hardlink to the repo file (same inode)
	homeFile := filepath.Join(home, ".bashrc")
	if err := os.Link(repoFile, homeFile); err != nil {
		t.Skip("hardlinks not supported")
	}

	db := &DB{}
	err := app.AddPath(db, homeFile, "bash", true)
	if err == nil {
		t.Fatal("expected error when source resolves to repo path")
	}
	if len(db.Files) != 0 {
		t.Error("should not have added any entries")
	}

	// Repo file should be untouched
	got := readFile(t, repoFile)
	if got != "original content" {
		t.Errorf("repo file corrupted: %q", got)
	}
}

func TestSameFile(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	writeFile(t, a, "content")
	writeFile(t, b, "content")

	if SameFile(a, b) {
		t.Error("different files reported as same")
	}
	if !SameFile(a, a) {
		t.Error("same file not detected")
	}

	// Symlink to same file
	link := filepath.Join(dir, "link")
	os.Symlink(a, link)
	if !SameFile(a, link) {
		t.Error("symlink to same file not detected")
	}

	// Nonexistent path
	if SameFile(a, filepath.Join(dir, "nope")) {
		t.Error("nonexistent path reported as same")
	}
}

// --- Remove tests ---

func TestRemoveByDst(t *testing.T) {
	app, _, _ := setupTest(t)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "sha256:abc", Template: true},
			{Src: "git/gitconfig", Dst: "~/.gitconfig", Hash: "sha256:def", Template: false},
		},
	}

	err := app.Remove(db, "~/.bashrc")
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file after remove, got %d", len(db.Files))
	}
	if db.Files[0].Src != "git/gitconfig" {
		t.Errorf("remaining file src = %q, want git/gitconfig", db.Files[0].Src)
	}
}

func TestRemoveByAbsPath(t *testing.T) {
	app, home, _ := setupTest(t)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "sha256:abc", Template: true},
		},
	}

	// Remove using the absolute path which gets collapsed to ~/
	err := app.Remove(db, filepath.Join(home, ".bashrc"))
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Files) != 0 {
		t.Fatalf("expected 0 files after remove, got %d", len(db.Files))
	}
}

func TestRemoveNotTracked(t *testing.T) {
	app, _, _ := setupTest(t)

	db := &DB{}

	err := app.Remove(db, "~/.bashrc")
	if err == nil {
		t.Fatal("expected error for untracked file")
	}
}

// --- Apply tests ---

func TestApplyBasic(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data:\n  name: testuser\n")

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "hello world")

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "", Template: false},
		},
	}

	data, _ := app.LoadConfig()
	updated, err := app.ApplyFile(&db.Files[0], data)
	if err != nil {
		t.Fatal(err)
	}
	if !updated {
		t.Error("expected file to be installed")
	}

	got := readFile(t, filepath.Join(home, ".bashrc"))
	if got != "hello world" {
		t.Errorf("installed content = %q", got)
	}
}

func TestApplyWithTemplate(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data:\n  name: mike\n  host: turnip\n")

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "hello {{ .name }} on {{ .host }}")

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "", Template: true},
		},
	}

	data, _ := app.LoadConfig()
	_, err := app.ApplyFile(&db.Files[0], data)
	if err != nil {
		t.Fatal(err)
	}

	got := readFile(t, filepath.Join(home, ".bashrc"))
	if got != "hello mike on turnip" {
		t.Errorf("installed content = %q, want %q", got, "hello mike on turnip")
	}
}

func TestApplyTemplateError(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data:\n  name: mike\n")

	writeFile(t, filepath.Join(dotfiles, "test", "conf"), "hello {{ .missing_key }}")

	db := &DB{
		Files: []FileEntry{
			{Src: "test/conf", Dst: "~/.testconf", Hash: "", Template: true},
		},
	}

	data, _ := app.LoadConfig()
	_, err := app.ApplyFile(&db.Files[0], data)
	if err == nil {
		t.Fatal("expected template error for missing key")
	}
	if !strings.Contains(err.Error(), "template") {
		t.Errorf("error should mention template: %v", err)
	}
}

func TestApplySkipsUnchanged(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data: {}\n")

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "same content")
	writeFile(t, filepath.Join(home, ".bashrc"), "same content")

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "", Template: false},
		},
	}

	data, _ := app.LoadConfig()
	updated, err := app.ApplyFile(&db.Files[0], data)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Error("expected no update when content matches")
	}
}

func TestApplyCreatesParentDirs(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data: {}\n")

	writeFile(t, filepath.Join(dotfiles, "nvim", "init.lua"), "vim config")

	db := &DB{
		Files: []FileEntry{
			{Src: "nvim/init.lua", Dst: "~/.config/nvim/init.lua", Hash: "", Template: false},
		},
	}

	data, _ := app.LoadConfig()
	_, err := app.ApplyFile(&db.Files[0], data)
	if err != nil {
		t.Fatal(err)
	}

	got := readFile(t, filepath.Join(home, ".config", "nvim", "init.lua"))
	if got != "vim config" {
		t.Errorf("content = %q", got)
	}
}

func TestApplyDryRun(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	app.DryRun = true
	writeConfig(t, home, "data: {}\n")

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "content")

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "", Template: false},
		},
	}

	data, _ := app.LoadConfig()
	updated, err := app.ApplyFile(&db.Files[0], data)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Error("dry run should not report updated")
	}
	if _, err := os.Stat(filepath.Join(home, ".bashrc")); !os.IsNotExist(err) {
		t.Error("file should not be created in dry run")
	}
}

func TestApplyPreservesMode(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data: {}\n")

	scriptPath := filepath.Join(dotfiles, "bash", "script.sh")
	writeFile(t, scriptPath, "#!/bin/bash\necho hi")
	os.Chmod(scriptPath, 0755)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/script.sh", Dst: "~/.script.sh", Hash: "", Template: false},
		},
	}

	data, _ := app.LoadConfig()
	app.ApplyFile(&db.Files[0], data)

	info, err := os.Stat(filepath.Join(home, ".script.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0111 == 0 {
		t.Error("executable bit not preserved")
	}
}

func TestApplyReplacesSymlink(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data:\n  name: mike\n")

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "hello {{ .name }}")

	// Destination is a symlink into the dotfiles repo (dotsync-style)
	dstPath := filepath.Join(home, ".bashrc")
	os.Symlink(filepath.Join(dotfiles, "bash", "bashrc"), dstPath)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "", Template: true},
		},
	}

	data, _ := app.LoadConfig()
	updated, err := app.ApplyFile(&db.Files[0], data)
	if err != nil {
		t.Fatal(err)
	}
	if !updated {
		t.Error("expected file to be applied")
	}

	// Should no longer be a symlink
	linfo, err := os.Lstat(dstPath)
	if err != nil {
		t.Fatal(err)
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		t.Error("destination should no longer be a symlink")
	}

	// Should contain rendered content, not template source
	got := readFile(t, dstPath)
	if got != "hello mike" {
		t.Errorf("content = %q, want %q", got, "hello mike")
	}

	// Repo template should be untouched
	repoContent := readFile(t, filepath.Join(dotfiles, "bash", "bashrc"))
	if repoContent != "hello {{ .name }}" {
		t.Errorf("repo template corrupted: %q", repoContent)
	}
}

func TestApplyErrorsOnParentSymlinkIntoRepo(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data: {}\n")

	writeFile(t, filepath.Join(dotfiles, "fish", "config.fish"), "set -x PATH /usr/bin")

	// Create directory symlink: ~/.config/fish -> dotfiles/fish
	fishConfig := filepath.Join(home, ".config", "fish")
	os.MkdirAll(filepath.Dir(fishConfig), 0755)
	os.Symlink(filepath.Join(dotfiles, "fish"), fishConfig)

	db := &DB{
		Files: []FileEntry{
			{Src: "fish/config.fish", Dst: "~/.config/fish/config.fish", Hash: "", Template: false},
		},
	}

	data, _ := app.LoadConfig()
	_, err := app.ApplyFile(&db.Files[0], data)
	if err == nil {
		t.Fatal("expected error when dst resolves into dotfiles via parent symlink")
	}
	if !strings.Contains(err.Error(), "symlinked directory") {
		t.Errorf("unexpected error: %v", err)
	}

	// Repo file should be untouched
	got := readFile(t, filepath.Join(dotfiles, "fish", "config.fish"))
	if got != "set -x PATH /usr/bin" {
		t.Errorf("repo file corrupted: %q", got)
	}
}

// --- Save tests ---

func TestSaveNoChanges(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	writeConfig(t, home, "data:\n  name: mike\n")

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "hello {{ .name }}")
	writeFile(t, filepath.Join(home, ".bashrc"), "hello mike")

	f := &FileEntry{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "", Template: true}

	data, _ := app.LoadConfig()
	updated, err := app.SaveFile(f, data)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Error("expected no changes when rendered matches installed")
	}
}

func TestSaveMissingDst(t *testing.T) {
	app, _, dotfiles := setupTest(t)

	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "content")

	f := &FileEntry{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "", Template: false}

	data := map[string]any{}
	updated, err := app.SaveFile(f, data)
	if err != nil {
		t.Fatal(err)
	}
	if updated {
		t.Error("should not report updated for missing dst")
	}
}

func TestSaveDirFindsUntracked(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	app.DryRun = true

	nvimDst := filepath.Join(home, ".config", "nvim")
	writeFile(t, filepath.Join(nvimDst, "init.lua"), "tracked")
	writeFile(t, filepath.Join(nvimDst, "newfile.lua"), "untracked")

	writeFile(t, filepath.Join(dotfiles, "nvim", "init.lua"), "tracked")

	db := &DB{
		Dirs: []DirEntry{
			{Group: "nvim", Dst: "~/.config/nvim"},
		},
		Files: []FileEntry{
			{Src: "nvim/init.lua", Dst: "~/.config/nvim/init.lua", Hash: "", Template: false},
		},
	}

	changed, err := app.SaveDir(db, &db.Dirs[0])
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Error("dry run should not report changes")
	}
}

func TestSaveDirRespectsIgnore(t *testing.T) {
	app, home, dotfiles := setupTest(t)
	app.DryRun = true

	nvimDst := filepath.Join(home, ".config", "nvim")
	writeFile(t, filepath.Join(nvimDst, "init.lua"), "tracked")
	writeFile(t, filepath.Join(nvimDst, "swap", "foo.swp"), "ignored")
	writeFile(t, filepath.Join(nvimDst, "debug.log"), "ignored")

	writeFile(t, filepath.Join(dotfiles, "nvim", "init.lua"), "tracked")

	db := &DB{
		Dirs: []DirEntry{
			{Group: "nvim", Dst: "~/.config/nvim", Ignore: []string{"*.log", "swap"}},
		},
		Files: []FileEntry{
			{Src: "nvim/init.lua", Dst: "~/.config/nvim/init.lua", Hash: "", Template: false},
		},
	}

	changed, err := app.SaveDir(db, &db.Dirs[0])
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Error("ignored files should not cause changes")
	}
}

// --- Edit tests ---

func TestFindTrackedFileByDst(t *testing.T) {
	app, _, _ := setupTest(t)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "sha256:abc", Template: true, Group: "bash"},
		},
	}

	f, err := app.FindTrackedFile(db, "~/.bashrc")
	if err != nil {
		t.Fatal(err)
	}
	if f.Src != "bash/bashrc" {
		t.Errorf("src = %q", f.Src)
	}
}

func TestFindTrackedFileByAbsPath(t *testing.T) {
	app, home, _ := setupTest(t)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "sha256:abc", Template: true, Group: "bash"},
		},
	}

	f, err := app.FindTrackedFile(db, filepath.Join(home, ".bashrc"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Src != "bash/bashrc" {
		t.Errorf("src = %q", f.Src)
	}
}

func TestFindTrackedFileBySrc(t *testing.T) {
	app, _, _ := setupTest(t)

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "sha256:abc", Template: true, Group: "bash"},
		},
	}

	f, err := app.FindTrackedFile(db, "bash/bashrc")
	if err != nil {
		t.Fatal(err)
	}
	if f.Src != "bash/bashrc" {
		t.Errorf("src = %q", f.Src)
	}
}

func TestFindTrackedFileNotTracked(t *testing.T) {
	app, _, _ := setupTest(t)

	db := &DB{}

	_, err := app.FindTrackedFile(db, "~/.bashrc")
	if err == nil {
		t.Fatal("expected error for untracked file")
	}
	if !strings.Contains(err.Error(), "not tracked") {
		t.Errorf("unexpected error: %v", err)
	}
}

// --- Config tests ---

func TestLoadConfigMissing(t *testing.T) {
	app, _, _ := setupTest(t)

	data, err := app.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Errorf("expected empty data, got %v", data)
	}
}

func TestLoadConfig(t *testing.T) {
	app, home, _ := setupTest(t)
	writeConfig(t, home, "data:\n  name: mike\n  host: turnip\n")

	data, err := app.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if data["name"] != "mike" {
		t.Errorf("name = %v, want mike", data["name"])
	}
	if data["host"] != "turnip" {
		t.Errorf("host = %v, want turnip", data["host"])
	}
}

// --- DB migration tests ---

func TestDBMigrateBackfillsGroupFromSrc(t *testing.T) {
	app, _, _ := setupTest(t)

	// Simulate old DB format: DirEntry has src but no group, FileEntry has no group
	oldDB := `dirs:
- src: nvim
  dst: ~/.config/nvim
files:
- src: bash/bashrc
  dst: ~/.bashrc
  hash: "sha256:abc"
  template: true
`
	writeFile(t, app.dbPath(), oldDB)

	db, err := app.LoadDB()
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Dirs) != 1 {
		t.Fatalf("expected 1 dir, got %d", len(db.Dirs))
	}
	if db.Dirs[0].Group != "nvim" {
		t.Errorf("dir group = %q, want %q", db.Dirs[0].Group, "nvim")
	}
	if db.Dirs[0].DepSrc != "" {
		t.Error("DepSrc should be cleared after migration")
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(db.Files))
	}
	if db.Files[0].Group != "bash" {
		t.Errorf("file group = %q, want %q", db.Files[0].Group, "bash")
	}

	// Save and reload — should persist the migrated values
	if err := app.SaveDB(db); err != nil {
		t.Fatal(err)
	}
	db2, err := app.LoadDB()
	if err != nil {
		t.Fatal(err)
	}
	if db2.Dirs[0].Group != "nvim" {
		t.Errorf("after save/reload: dir group = %q", db2.Dirs[0].Group)
	}
	if db2.Files[0].Group != "bash" {
		t.Errorf("after save/reload: file group = %q", db2.Files[0].Group)
	}
}

func TestAddReaddWithDifferentGroup(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	writeFile(t, filepath.Join(home, ".bashrc"), "content v1")

	db := &DB{}
	// First add under group "old"
	if err := app.AddPath(db, filepath.Join(home, ".bashrc"), "old", true); err != nil {
		t.Fatal(err)
	}
	if db.Files[0].Src != "old/bashrc" {
		t.Fatalf("initial src = %q", db.Files[0].Src)
	}

	// Re-add under group "new" — should update entry and warn about old src
	writeFile(t, filepath.Join(home, ".bashrc"), "content v2")
	if err := app.AddPath(db, filepath.Join(home, ".bashrc"), "new", true); err != nil {
		t.Fatal(err)
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file entry (updated), got %d", len(db.Files))
	}
	f := db.Files[0]
	if f.Src != "new/bashrc" {
		t.Errorf("src = %q, want %q", f.Src, "new/bashrc")
	}
	if f.Group != "new" {
		t.Errorf("group = %q, want %q", f.Group, "new")
	}

	// New repo file should exist
	got := readFile(t, filepath.Join(dotfiles, "new", "bashrc"))
	if got != "content v2" {
		t.Errorf("new repo content = %q", got)
	}

	// Old repo file should still exist (orphaned — user must clean up)
	got = readFile(t, filepath.Join(dotfiles, "old", "bashrc"))
	if got != "content v1" {
		t.Errorf("old repo content = %q", got)
	}
}

func TestAddRepoFileConflictUntracked(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	// Pre-existing repo file not tracked in DB
	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "old repo content")

	// Source file with different content
	writeFile(t, filepath.Join(home, ".bashrc"), "new content")

	db := &DB{}
	err := app.AddPath(db, filepath.Join(home, ".bashrc"), "bash", true)
	if err == nil {
		t.Fatal("expected error when repo file exists with different content and is not tracked")
	}
	if !strings.Contains(err.Error(), "already exists with different content") {
		t.Errorf("unexpected error: %v", err)
	}

	// Repo file should be untouched
	got := readFile(t, filepath.Join(dotfiles, "bash", "bashrc"))
	if got != "old repo content" {
		t.Errorf("repo file was overwritten: %q", got)
	}

	if len(db.Files) != 0 {
		t.Error("should not have added any entries")
	}
}

func TestAddRepoFileConflictTracked(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	// File already tracked in DB and repo
	writeFile(t, filepath.Join(dotfiles, "bash", "bashrc"), "old content")
	writeFile(t, filepath.Join(home, ".bashrc"), "new content")

	db := &DB{
		Files: []FileEntry{
			{Src: "bash/bashrc", Dst: "~/.bashrc", Hash: "sha256:old", Template: true, Group: "bash"},
		},
	}

	err := app.AddPath(db, filepath.Join(home, ".bashrc"), "bash", true)
	if err != nil {
		t.Fatal(err)
	}

	// Should overwrite — re-adding a tracked file is safe
	got := readFile(t, filepath.Join(dotfiles, "bash", "bashrc"))
	if got != "new content" {
		t.Errorf("repo content = %q, want %q", got, "new content")
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(db.Files))
	}
}

func TestAddSrcCollision(t *testing.T) {
	app, home, _ := setupTest(t)

	// Two different files that would map to the same src under the same group.
	// ~/.bashrc -> home/bashrc
	writeFile(t, filepath.Join(home, ".bashrc"), "file 1")

	db := &DB{}
	err := app.AddPath(db, filepath.Join(home, ".bashrc"), "home", true)
	if err != nil {
		t.Fatal(err)
	}

	// Now create a file outside home that also maps to home/bashrc
	// (outside home falls back to basename only).
	tmpFile := filepath.Join(t.TempDir(), ".bashrc")
	writeFile(t, tmpFile, "file 2")

	err = app.AddPath(db, tmpFile, "home", true)
	if err == nil {
		t.Fatal("expected error for src collision")
	}
	if !strings.Contains(err.Error(), "already used by") {
		t.Errorf("unexpected error: %v", err)
	}

	if len(db.Files) != 1 {
		t.Errorf("expected 1 file, got %d", len(db.Files))
	}
}

func TestAddFilePreservesPathStructure(t *testing.T) {
	app, home, dotfiles := setupTest(t)

	writeFile(t, filepath.Join(home, ".config", "starship.toml"), "format = '$all'")

	db := &DB{}
	err := app.AddPath(db, filepath.Join(home, ".config", "starship.toml"), "starship", true)
	if err != nil {
		t.Fatal(err)
	}

	if len(db.Files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(db.Files))
	}
	f := db.Files[0]
	if f.Src != "starship/config/starship.toml" {
		t.Errorf("src = %q, want %q", f.Src, "starship/config/starship.toml")
	}

	got := readFile(t, filepath.Join(dotfiles, "starship", "config", "starship.toml"))
	if got != "format = '$all'" {
		t.Errorf("repo content = %q", got)
	}
}
