package dotsmiles

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type FileEntry struct {
	Src      string `yaml:"src"`
	Dst      string `yaml:"dst"`
	Hash     string `yaml:"hash"`
	Template bool   `yaml:"template"`
	Group    string `yaml:"group"`
}

type DirEntry struct {
	Group     string   `yaml:"group"`
	DepSrc    string   `yaml:"src,omitempty"` // deprecated: migrated to Group on load
	Dst       string   `yaml:"dst"`
	Ignore    []string `yaml:"ignore,omitempty"`
}

type DB struct {
	Dirs  []DirEntry  `yaml:"dirs,omitempty"`
	Files []FileEntry `yaml:"files,omitempty"`
}

func (a *App) dbPath() string {
	return filepath.Join(a.DotfilesDir, "dotsmiles.db")
}

func (a *App) LoadDB() (*DB, error) {
	data, err := os.ReadFile(a.dbPath())
	if err != nil {
		if os.IsNotExist(err) {
			return &DB{}, nil
		}
		return nil, err
	}
	var db DB
	if err := yaml.Unmarshal(data, &db); err != nil {
		return nil, err
	}
	db.migrate()
	return &db, nil
}

// migrate backfills missing fields from older DB formats.
func (db *DB) migrate() {
	for i := range db.Dirs {
		d := &db.Dirs[i]
		if d.Group == "" && d.DepSrc != "" {
			d.Group = d.DepSrc
		}
		d.DepSrc = "" // clear so it won't be written back
	}
	for i := range db.Files {
		f := &db.Files[i]
		if f.Group == "" && f.Src != "" {
			f.Group = strings.SplitN(f.Src, string(filepath.Separator), 2)[0]
		}
	}
}

func (a *App) SaveDB(db *DB) error {
	if a.DryRun {
		return nil
	}
	data, err := yaml.Marshal(db)
	if err != nil {
		return err
	}
	return os.WriteFile(a.dbPath(), data, 0644)
}

func (db *DB) FindFile(dst string) *FileEntry {
	for i := range db.Files {
		if db.Files[i].Dst == dst {
			return &db.Files[i]
		}
	}
	return nil
}

func (db *DB) FindFileBySrc(src string) *FileEntry {
	for i := range db.Files {
		if db.Files[i].Src == src {
			return &db.Files[i]
		}
	}
	return nil
}

func (db *DB) FindDir(dst string) *DirEntry {
	for i := range db.Dirs {
		if db.Dirs[i].Dst == dst {
			return &db.Dirs[i]
		}
	}
	return nil
}

func (db *DB) RemoveFile(dst string) bool {
	for i := range db.Files {
		if db.Files[i].Dst == dst {
			db.Files = append(db.Files[:i], db.Files[i+1:]...)
			return true
		}
	}
	return false
}

// AddOrUpdateFile adds or updates a tracked file entry.
// Returns the previous src path if the entry existed and src changed (empty otherwise).
func (db *DB) AddOrUpdateFile(src, dst, hash, group string, tmpl bool) (oldSrc string) {
	existing := db.FindFile(dst)
	if existing != nil {
		if existing.Src != src {
			oldSrc = existing.Src
		}
		existing.Src = src
		existing.Hash = hash
		existing.Template = tmpl
		existing.Group = group
		return oldSrc
	}
	db.Files = append(db.Files, FileEntry{
		Src:      src,
		Dst:      dst,
		Hash:     hash,
		Template: tmpl,
		Group:    group,
	})
	return ""
}
