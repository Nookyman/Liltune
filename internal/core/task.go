package core

import (
	"context"
	"time"
)

// TaskManager runs periodic background work: refreshing the real player status
// and login state (from the web page in browser mode, from the native player in
// api mode) so the terminal stays in sync.
type TaskManager struct {
	cmds *CommandManager
}

// NewTaskManager creates a TaskManager bound to a command manager.
func NewTaskManager(cmds *CommandManager) *TaskManager {
	return &TaskManager{cmds: cmds}
}

// Run polls until ctx is cancelled. Status is polled every 500ms so the
// terminal feels responsive; the login cookie every 20 ticks (~10s).
func (t *TaskManager) Run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	tick := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tick++
			t.cmds.RefreshStatus()
			if tick%20 == 0 {
				t.cmds.RefreshLogin()
			}
		}
	}
}
