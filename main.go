package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"dotsmiles/dotsmiles"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fatalf("could not determine home directory: %v", err)
	}

	dotfilesDir := os.Getenv("DOTFILES_DIR")
	if dotfilesDir == "" {
		dotfilesDir = filepath.Join(home, ".dotfiles")
	}

	args := os.Args[1:]
	var dryRun bool
	var cmdArgs []string
	for _, a := range args {
		switch a {
		case "-h", "--help":
			usage()
			os.Exit(0)
		case "-n", "--dry-run":
			dryRun = true
		default:
			cmdArgs = append(cmdArgs, a)
		}
	}

	if len(cmdArgs) == 0 {
		usage()
		os.Exit(0)
	}

	app := &dotsmiles.App{
		HomeDir:     home,
		DotfilesDir: dotfilesDir,
		DryRun:      dryRun,
		Reconciler:  &cliReconciler{},
	}

	cmd := cmdArgs[0]
	cmdArgs = cmdArgs[1:]

	switch cmd {
	case "add":
		cmdAdd(app, cmdArgs)
	case "apply":
		cmdApply(app, cmdArgs)
	case "save":
		cmdSave(app, cmdArgs)
	case "remove":
		cmdRemove(app, cmdArgs)
	case "diff":
		cmdDiff(app, cmdArgs)
	case "edit":
		cmdEdit(app, cmdArgs)
	case "help":
		usage()
		os.Exit(0)
	default:
		fatalf("unknown command: %s", cmd)
	}
}

func cmdAdd(app *dotsmiles.App, args []string) {
	group := "home"
	noTemplate := false
	var paths []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--group":
			i++
			if i >= len(args) {
				fatal("--group requires a value")
			}
			group = args[i]
		case "--no-template":
			noTemplate = true
		default:
			if strings.HasPrefix(args[i], "-") {
				fatalf("unknown flag: %s", args[i])
			}
			paths = append(paths, args[i])
		}
	}

	if len(paths) == 0 {
		fatal("add requires at least one path")
	}

	db, err := app.LoadDB()
	if err != nil {
		fatalf("loading db: %v", err)
	}

	for _, p := range paths {
		if err := app.AddPath(db, p, group, !noTemplate); err != nil {
			fatalf("adding %s: %v", p, err)
		}
	}

	if err := app.SaveDB(db); err != nil {
		fatalf("saving db: %v", err)
	}
}

func cmdApply(app *dotsmiles.App, args []string) {
	if len(args) > 0 {
		fatalf("apply takes no arguments")
	}

	db, err := app.LoadDB()
	if err != nil {
		fatalf("loading db: %v", err)
	}

	data, err := app.LoadConfig()
	if err != nil {
		fatalf("loading config: %v", err)
	}

	changed := false
	for i := range db.Files {
		updated, err := app.ApplyFile(&db.Files[i], data)
		if err != nil {
			fatalf("applying %s: %v", db.Files[i].Src, err)
		}
		if updated {
			changed = true
		}
	}

	if changed {
		if err := app.SaveDB(db); err != nil {
			fatalf("saving db: %v", err)
		}
	}
}

func cmdSave(app *dotsmiles.App, args []string) {
	if len(args) > 0 {
		fatalf("save takes no arguments")
	}

	db, err := app.LoadDB()
	if err != nil {
		fatalf("loading db: %v", err)
	}

	data, err := app.LoadConfig()
	if err != nil {
		fatalf("loading config: %v", err)
	}

	changed := false

	for i := range db.Files {
		updated, err := app.SaveFile(&db.Files[i], data)
		if err != nil {
			fatalf("saving %s: %v", db.Files[i].Src, err)
		}
		if updated {
			changed = true
		}
	}

	for i := range db.Dirs {
		dirChanged, err := app.SaveDir(db, &db.Dirs[i])
		if err != nil {
			fatalf("scanning %s: %v", db.Dirs[i].Dst, err)
		}
		if dirChanged {
			changed = true
		}
	}

	if changed {
		if err := app.SaveDB(db); err != nil {
			fatalf("saving db: %v", err)
		}
	}
}

func cmdRemove(app *dotsmiles.App, args []string) {
	if len(args) == 0 {
		fatal("remove requires at least one path")
	}

	db, err := app.LoadDB()
	if err != nil {
		fatalf("loading db: %v", err)
	}

	for _, p := range args {
		if err := app.Remove(db, p); err != nil {
			fatalf("%v", err)
		}
	}

	if err := app.SaveDB(db); err != nil {
		fatalf("saving db: %v", err)
	}
}

func cmdDiff(app *dotsmiles.App, args []string) {
	if len(args) > 0 {
		fatalf("diff takes no arguments")
	}

	db, err := app.LoadDB()
	if err != nil {
		fatalf("loading db: %v", err)
	}

	data, err := app.LoadConfig()
	if err != nil {
		fatalf("loading config: %v", err)
	}

	for i := range db.Files {
		if err := app.DiffFile(&db.Files[i], data); err != nil {
			fatalf("diffing %s: %v", db.Files[i].Src, err)
		}
	}
}

func cmdEdit(app *dotsmiles.App, args []string) {
	if len(args) != 1 {
		fatal("edit requires exactly one path")
	}

	db, err := app.LoadDB()
	if err != nil {
		fatalf("loading db: %v", err)
	}

	f, err := app.FindTrackedFile(db, args[0])
	if err != nil {
		fatalf("%v", err)
	}

	srcPath := filepath.Join(app.DotfilesDir, f.Src)
	configPath := filepath.Join(app.HomeDir, ".local", "dotsmiles", "config.yaml")

	cmd := exec.Command("nvim", srcPath, configPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fatalf("nvim: %v", err)
	}

	data, err := app.LoadConfig()
	if err != nil {
		fatalf("loading config: %v", err)
	}

	updated, err := app.ApplyFile(f, data)
	if err != nil {
		fatalf("render failed: %v", err)
	}
	if updated {
		if err := app.SaveDB(db); err != nil {
			fatalf("saving db: %v", err)
		}
	}
}

// --- CLI reconciler ---

type cliReconciler struct{}

func (r *cliReconciler) Reconcile(installedPath, templatePath string) error {
	cmd := exec.Command("nvim", "-d", installedPath, templatePath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (r *cliReconciler) ShowDiff(rendered []byte, dstPath, srcName string) {
	tmp, err := os.CreateTemp("", "dotsmiles-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	tmp.Write(rendered)
	tmp.Close()

	cmd := exec.Command("diff", "-u",
		"--label", "installed:"+dstPath, dstPath,
		"--label", "rendered:"+srcName, tmp.Name(),
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()
}

func (r *cliReconciler) PromptApply(dstPath string) bool {
	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("Apply rendered template to %s? [y/n] ", dstPath)
	answer, _ := reader.ReadString('\n')
	return strings.TrimSpace(strings.ToLower(answer)) == "y"
}

func (r *cliReconciler) PromptUntracked(path string) (string, string) {
	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("  [t]rack, [i]gnore pattern, [s]kip? ")
	answer, _ := reader.ReadString('\n')
	action := strings.TrimSpace(strings.ToLower(answer))

	if action == "i" {
		fmt.Printf("  ignore pattern (default: %s): ", filepath.Base(path))
		pattern, _ := reader.ReadString('\n')
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			pattern = filepath.Base(path)
		}
		return "i", pattern
	}

	return action, ""
}

// --- Helpers ---

func usage() {
	fmt.Fprintf(os.Stderr, `dotsmiles - simple dotfile manager

Usage: dotsmiles [-n] <command> [args...]

Commands:
  add <path>... [--group NAME] [--no-template]   Track files
  remove <path>...                                Untrack files
  apply                                           Install tracked files
  save                                            Reconcile changes
  diff                                            Show diffs between installed and rendered
  edit <path>                                     Edit source and config in nvim

Global flags:
  -n, --dry-run   Show what would be done without modifying files
`)
}

func fatal(msg string) {
	fmt.Fprintf(os.Stderr, "error: %s\n", msg)
	os.Exit(1)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
