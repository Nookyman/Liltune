package core

import (
	"context"
	"encoding/json"

	"liltune/internal/config"
	"liltune/internal/model"
	"liltune/internal/ncm"
	"liltune/internal/player"
	"liltune/internal/store"
)

// Engine is the composition root shared by the terminal UI and the HTTP API. It
// owns the music controller, the shared state, the command layer and the queue.
type Engine struct {
	Cfg   *config.Config
	State *StateManager
	Cmds  *CommandManager
	Queue *player.Queue
	Ctrl  *ncm.Controller
	Store *store.Store

	taskCancel context.CancelFunc
}

// NewEngine assembles an Engine from a ready music controller and play queue.
func NewEngine(cfg *config.Config, ctrl *ncm.Controller, queue *player.Queue) *Engine {
	state := NewStateManager()
	state.setMode(ctrl.Mode())
	cmds := NewCommandManager(ctrl, state, queue)
	return &Engine{
		Cfg:   cfg,
		State: state,
		Cmds:  cmds,
		Queue: queue,
		Ctrl:  ctrl,
	}
}

// SetStore attaches an optional persistent store and propagates it downstream.
func (e *Engine) SetStore(st *store.Store) {
	e.Store = st
	e.Cmds.SetStore(st)
	if st != nil {
		if v, ok, err := st.Get("playback_mode"); err == nil && ok && model.ValidMode(v) {
			_ = e.Ctrl.SetMode(model.Mode(v))
			e.State.setMode(model.Mode(v))
		}
	}
}

// RestoreQueue reloads the persisted queue into shared state, if any.
func (e *Engine) RestoreQueue() {
	if e.Store == nil {
		return
	}
	v, ok, err := e.Store.Get("queue")
	if err != nil || !ok {
		return
	}
	var songs []model.Song
	if json.Unmarshal([]byte(v), &songs) == nil && len(songs) > 0 {
		e.Queue.SetSongs(songs)
		e.State.SetResults(songs)
	}
}

// Start begins the background status/login poller.
func (e *Engine) Start(parent context.Context) error {
	taskCtx, cancel := context.WithCancel(parent)
	e.taskCancel = cancel

	// Reflect the persisted login immediately instead of waiting for the first
	// periodic refresh (~10s), which used to show "请先登录" to logged-in users.
	go e.Cmds.RefreshLogin()
	go NewTaskManager(e.Cmds).Run(taskCtx)
	return nil
}

// Close shuts down the poller and the music controller.
func (e *Engine) Close() {
	if e.taskCancel != nil {
		e.taskCancel()
	}
	if e.Ctrl != nil {
		_ = e.Ctrl.Close()
	}
}
