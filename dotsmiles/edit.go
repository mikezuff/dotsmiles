package dotsmiles

import (
	"fmt"
	"strings"
)

// FindTrackedFile looks up a tracked file by dst, absolute path, or repo-relative src.
func (a *App) FindTrackedFile(db *DB, path string) (*FileEntry, error) {
	f := db.FindFile(path)
	if f == nil {
		collapsed := a.CollapsePath(path)
		if collapsed != path {
			f = db.FindFile(collapsed)
		}
	}
	if f == nil {
		for i := range db.Files {
			if db.Files[i].Src == path || strings.HasSuffix(db.Files[i].Src, "/"+path) {
				f = &db.Files[i]
				break
			}
		}
	}
	if f == nil {
		return nil, fmt.Errorf("%s is not tracked", path)
	}
	return f, nil
}
