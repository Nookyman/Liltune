package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"liltune/internal/model"
	"liltune/internal/player"
	"liltune/internal/store"
)

func TestModeKeyAndRestore(t *testing.T) {
	env := newTestEnv(t)
	db, err := store.Open(filepath.Join(t.TempDir(), "mode.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	env.eng.SetStore(db)
	m := env.model
	m.width, m.height = 100, 30
	m.input.SetValue("正在输入")
	for i, want := range []model.Mode{model.ModeShuffle, model.ModeSequential, model.ModeLoopOne, model.ModeLoop, model.ModeShuffle} {
		m.page = []Page{PageHome, PageSearch, PagePlaylist, PagePlaylistSongs, PageLyric}[i]
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyF2})
		runCmd(t, cmd)
		if env.eng.Ctrl.Mode() != want || !strings.Contains(m.View(), player.ModeName(want)) || m.input.Value() != "正在输入" {
			t.Fatalf("page %d: %s", m.page, m.View())
		}
	}
	restored := newTestEnv(t)
	restored.eng.SetStore(db)
	if restored.eng.Ctrl.Mode() != model.ModeShuffle || restored.eng.State.Status().Mode != model.ModeShuffle {
		t.Fatal("mode not restored")
	}
	for _, name := range []string{"顺序", "sequential"} {
		if _, err := restored.eng.Cmds.Execute("/mode " + name); err != nil || restored.eng.Ctrl.Mode() != model.ModeSequential {
			t.Fatal(name, err)
		}
	}
}
