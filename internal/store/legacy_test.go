package store

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// Existing user state must survive switching from SQLite to files.
func TestImportLegacy(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python 3 needed to create legacy fixture")
	}
	dir := t.TempDir()
	db := filepath.Join(dir, "liltune.db")
	const create = "import sqlite3,sys; db=sqlite3.connect(sys.argv[1]); db.execute('create table kv(k text primary key,v text)'); db.executemany('insert into kv values(?,?)',[('queue','[]'),('playback_mode','loop')]); db.commit()"
	if out, err := exec.Command(python, "-I", "-c", create, db).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Set("playback_mode", "shuffle"); err != nil {
		t.Fatal(err)
	}
	if err = s.ImportLegacy(); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"queue": "[]", "playback_mode": "shuffle"} {
		got, ok, err := s.Get(key)
		if err != nil || !ok || got != want {
			t.Fatal(key, got, ok, err)
		}
	}
}
