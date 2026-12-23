package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/nwassom/ezmux/internal/tmux"
)

type sessionsMsg struct {
	requestID        uint64
	sessions         []tmux.Session
	currentSessionID string
	currentWindowID  string
	err              error
}
type previewMsg struct {
	requestID uint64
	panes     []tmux.PanePreview
	err       error
}
type resizeMsg struct{ err error }
type renameTarget uint8

const (
	renameNone renameTarget = iota
	renameWindow
	renameSession
	createWindow
	createSession
)

type renameMsg struct{ err error }
type createMsg struct {
	target renameTarget
	id     string
	err    error
}
type deleteTarget uint8

const (
	deleteNone deleteTarget = iota
	deleteWindow
	deleteSession
)

type deleteMsg struct{ err error }
type moveTickMsg struct{}
type moveResultMsg struct{ err error }
type tickMsg time.Time

type Model struct {
	client                      tmux.Client
	theme                       viewTheme
	sessions                    []tmux.Session
	sessionCursor, windowCursor int
	sessionWindows              map[string]string
	originWindowID              string
	sessionsRequest             uint64
	sessionsLoading             bool
	previewRequest              uint64
	initialized                 bool
	windowScrollStart           int
	windowScrollFrozen          bool
	moveMode, moveAnimating     bool
	moveSession                 tmux.Session
	moveWindows                 []tmux.Window
	moveFrom, moveTo, moveFrame int
	moveErr                     string
	createMode                  bool
	createdTarget               renameTarget
	createdID                   string
	deleteMode                  bool
	deleteTarget                deleteTarget
	deleteID, deleteName        string
	deleteLastWindow            bool
	deleteBusy                  bool
	deleteErr                   string
	mouseDown                   bool
	mouseDownIndex              int
	mouseDownY                  int
	mouseDownSession            tmux.Session
	mouseDownWindow             tmux.Window
	preview                     []tmux.PanePreview
	previewErr                  error
	resizeErr                   string
	renameTarget                renameTarget
	renameID, renameValue       string
	renameErr                   string
	err                         error
	width, height               int
}

func New() Model {
	return Model{client: tmux.Client{}, theme: loadViewTheme(), sessionsRequest: 1, sessionsLoading: true}
}
func (m Model) Init() tea.Cmd {
	return tea.Batch(load(m.client, m.sessionsRequest, true), tea.Tick(350*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) }))
}
