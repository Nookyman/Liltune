package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// ImportLegacy reads the previous SQLite store only when a state file is
// missing. The database is always opened read-only and left available for rollback.
func (s *Store) ImportLegacy() error {
	db := filepath.Join(s.dir, "liltune.db")
	if _, err := os.Stat(db); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	var missing []string
	for _, key := range []string{"queue", "playback_mode"} {
		_, ok, err := s.Get(key)
		if err != nil {
			return err
		}
		if !ok {
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	const query = "SELECT k,v FROM kv WHERE k IN ('queue','playback_mode')"
	var cmd *exec.Cmd
	if exe, err := exec.LookPath("sqlite3"); err == nil {
		cmd = exec.Command(exe, "-readonly", "-json", db, query)
	} else {
		const script = "import sqlite3,json,sys,pathlib; db=sqlite3.connect(pathlib.Path(sys.argv[1]).resolve().as_uri()+'?mode=ro',uri=True); print(json.dumps([dict(k=k,v=v) for k,v in db.execute(sys.argv[2])]))"
		for _, name := range []string{"python3", "python"} {
			if exe, err := exec.LookPath(name); err == nil {
				cmd = exec.Command(exe, "-I", "-c", script, db, query)
				break
			}
		}
	}
	if cmd == nil {
		return fmt.Errorf("旧设置仍保存在 %s；安装 sqlite3 或 Python 3 后可导入尚未设置的项目", db)
	}
	data, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("read legacy database %s: %w", db, err)
	}
	var rows []struct{ K, V string }
	if len(data) > 0 {
		if err := json.Unmarshal(data, &rows); err != nil {
			return err
		}
	}
	defaults := map[string]string{"queue": "[]", "playback_mode": "loop"}
	for _, row := range rows {
		defaults[row.K] = row.V
	}
	for _, key := range missing {
		if err := s.Set(key, defaults[key]); err != nil {
			return err
		}
	}
	return nil
}
