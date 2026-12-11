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

// Keep slow HTTP login checks off the playback polling loop.
func (t *TaskManager) Run(ctx context.Context) {
	go func() {
		login := time.NewTicker(10 * time.Second)
		defer login.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-login.C:
				t.cmds.RefreshLogin()
			}
		}
	}()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.cmds.RefreshStatus()
		}
	}
}
