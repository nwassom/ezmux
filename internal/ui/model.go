package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/nwassom/ezmux/internal/tmux"
)

type sessionsMsg struct {
	sessions []tmux.Session
	err      error
}
type previewMsg struct {
	panes []tmux.PanePreview
	err   error
}
type renameTarget uint8

const (
	renameNone renameTarget = iota
	renameWindow
	renameSession
)

type renameMsg struct{ err error }
type moveTickMsg struct{}
type moveResultMsg struct{ err error }
type tickMsg time.Time

type Model struct {
	client                      tmux.Client
	sessions                    []tmux.Session
	sessionCursor, windowCursor int
	windowScrollStart           int
	windowScrollFrozen          bool
	moveMode, moveAnimating     bool
	moveSession                 tmux.Session
	moveWindows                 []tmux.Window
	moveFrom, moveTo, moveFrame int
	moveErr                     string
	mouseDown                   bool
	mouseDownIndex              int
	mouseDownY                  int
	mouseDownSession            tmux.Session
	mouseDownWindow             tmux.Window
	preview                     []tmux.PanePreview
	previewErr                  error
	renameTarget                renameTarget
	renameID, renameValue       string
	renameErr                   string
	err                         error
	width, height               int
}

func New() Model { return Model{client: tmux.Client{}} }
func (m Model) Init() tea.Cmd {
	return tea.Batch(load(m.client), tea.Tick(350*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) }))
}
