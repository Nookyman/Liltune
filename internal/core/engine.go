package core

import (
	"context"
	"encoding/json"
	"fmt"

	"netease/internal/browser"
	"netease/internal/config"
	"netease/internal/model"
	"netease/internal/player"
	"netease/internal/store"
	"netease/internal/web"
)

// Engine is the composition root shared by the terminal UI and the HTTP API.
// It owns one browser session, one web controller and one shared state.
type Engine struct {
	Cfg     *config.Config
	State   *StateManager
	Cmds    *CommandManager
	Queue   *player.Queue
	Bus     *EventBus
	Web     *web.Controller
	Browser *browser.Manager
	Store   *store.Store

	taskCancel context.CancelFunc
}

// NewEngine builds an Engine from configuration and a resolved browser.
func NewEngine(cfg *config.Config, info *browser.Info, userDataDir string) *Engine {
	mgr := browser.NewManager(info, cfg.Browser.Headless, userDataDir, cfg.Debug)
	wc := web.NewController(mgr, cfg.Debug)
	state := NewStateManager()
	q := player.NewQueue()
	bus := NewEventBus()
	cmds := NewCommandManager(wc, state, q, bus)

	return &Engine{
		Cfg:     cfg,
		State:   state,
		Cmds:    cmds,
		Queue:   q,
		Bus:     bus,
		Web:     wc,
		Browser: mgr,
	}
}

// SetStore attaches an optional persistent store and propagates it downstream.
func (e *Engine) SetStore(st *store.Store) {
	e.Store = st
	e.Cmds.SetStore(st)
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

// Start launches the browser, navigates to the startup URL, and begins the
// background status poller.
func (e *Engine) Start(parent context.Context) error {
	ctx, err := e.Browser.Start(parent)
	if err != nil {
		return fmt.Errorf("start browser: %w", err)
	}
	e.Web.SetContext(ctx)

	if err := e.Browser.Navigate(e.Cfg.Browser.StartupURL); err != nil {
		return fmt.Errorf("navigate to %s: %w", e.Cfg.Browser.StartupURL, err)
	}

	taskCtx, cancel := context.WithCancel(parent)
	e.taskCancel = cancel
	go NewTaskManager(e.Cmds).Run(taskCtx)
	return nil
}

// Close shuts down the poller and the browser.
func (e *Engine) Close() {
	if e.taskCancel != nil {
		e.taskCancel()
	}
	e.Browser.Close()
}
