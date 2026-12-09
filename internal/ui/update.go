package ui

import (
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/nwassom/ezmux/internal/tmux"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, resizeFloatingPane(m.client)
	case sessionsMsg:
		m.err, m.sessions = msg.err, msg.sessions
		m.sessionCursor = min(m.sessionCursor, max(0, len(m.sessions)-1))
		m.windowCursor = min(m.windowCursor, max(0, len(m.windows())-1))
		return m, m.refreshPreview()
	case previewMsg:
		m.preview = msg.panes
		m.previewErr = msg.err
	case tickMsg:
		return m, tea.Batch(load(m.client), resizeFloatingPane(m.client), tea.Tick(350*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) }))
	case switchMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		return m, tea.Quit
	case renameMsg:
		if msg.err != nil {
			m.renameErr = msg.err.Error()
			return m, nil
		}
		m.renameTarget, m.renameID, m.renameValue, m.renameErr = renameNone, "", "", ""
		return m, load(m.client)
	case moveTickMsg:
		if !m.moveAnimating {
			return m, nil
		}
		if m.moveFrame == m.moveTo {
			session, windows := m.moveSession, append([]tmux.Window(nil), m.moveWindows...)
			from, to := m.moveFrom, m.moveTo
			return m, func() tea.Msg { return moveResultMsg{err: m.client.MoveWindow(session, windows, from, to)} }
		}
		if m.moveFrame < m.moveTo {
			m.moveFrame++
		} else {
			m.moveFrame--
		}
		return m, tea.Tick(35*time.Millisecond, func(time.Time) tea.Msg { return moveTickMsg{} })
	case moveResultMsg:
		m.windowCursor = m.moveTo
		m.resetMove()
		m.moveErr = ""
		if msg.err != nil {
			m.moveErr = msg.err.Error()
		}
		return m, load(m.client)
	case tea.MouseMotionMsg:
		return m.handleMouseMotion(msg.Mouse())
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			return m.handleMouseDown(msg.Mouse())
		}
	case tea.MouseReleaseMsg:
		if msg.Button == tea.MouseLeft || m.mouseDown {
			return m.handleMouseRelease(msg.Mouse())
		}
	case tea.KeyPressMsg:
		if m.moveAnimating {
			return m, nil
		}
		if m.moveMode {
			switch msg.String() {
			case "esc", "q", "ctrl+c":
				m = m.resetMove()
				return m, nil
			case "up", "k":
				m.moveTo = max(0, m.moveTo-1)
			case "down", "j":
				m.moveTo = min(len(m.moveWindows)-1, m.moveTo+1)
			case "enter":
				return m.startMoveAnimation()
			}
			return m, nil
		}
		if m.renameTarget != renameNone {
			return m.handleRenameKey(msg)
		}
		switch msg.String() {
		case "esc":
			if m.mouseDown {
				m = m.resetMove()
				return m, nil
			}
			return m, tea.Quit
		case "q", "ctrl+c":
			return m, tea.Quit
		case "left", "h":
			m.sessionCursor = wrap(m.sessionCursor-1, len(m.sessions))
			m.windowCursor = 0
			m.windowScrollFrozen = false
			return m, m.refreshPreview()
		case "right", "l":
			m.sessionCursor = wrap(m.sessionCursor+1, len(m.sessions))
			m.windowCursor = 0
			m.windowScrollFrozen = false
			return m, m.refreshPreview()
		case "up", "k":
			m.windowScrollFrozen = false
			m.windowCursor = wrap(m.windowCursor-1, len(m.windows()))
			return m, m.refreshPreview()
		case "down", "j":
			m.windowScrollFrozen = false
			m.windowCursor = wrap(m.windowCursor+1, len(m.windows()))
			return m, m.refreshPreview()
		case "enter":
			if session, window, ok := m.selection(); ok {
				return m, func() tea.Msg { return switchMsg{err: m.client.Switch(session, window)} }
			}
		case "m":
			if session, _, ok := m.selection(); ok && len(m.windows()) > 1 {
				m.windowScrollFrozen = false
				m = m.beginMove(session, m.windows(), m.windowCursor)
			}
		case ",":
			if _, window, ok := m.selection(); ok {
				m = m.startRename(renameWindow, window.ID)
			}
		case "$":
			if m.sessionCursor >= 0 && m.sessionCursor < len(m.sessions) {
				session := m.sessions[m.sessionCursor]
				m = m.startRename(renameSession, session.ID)
			}
		case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
			index, _ := strconv.Atoi(msg.String())
			for i, window := range m.windows() {
				if window.Index == index {
					m.windowScrollFrozen = false
					m.windowCursor = i
					return m, m.refreshPreview()
				}
			}
		}
	}
	return m, nil
}

func (m Model) beginMove(session tmux.Session, windows []tmux.Window, from int) Model {
	m.moveMode, m.moveAnimating = true, false
	m.moveSession = session
	m.moveWindows = append([]tmux.Window(nil), windows...)
	m.moveFrom, m.moveTo, m.moveFrame = from, from, from
	m.moveErr = ""
	return m
}

func (m Model) startRename(target renameTarget, id string) Model {
	m.renameTarget, m.renameID, m.renameValue, m.renameErr = target, id, "", ""
	return m
}

func (m Model) handleRenameKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		m.renameTarget, m.renameID, m.renameValue, m.renameErr = renameNone, "", "", ""
	case "enter":
		if strings.TrimSpace(m.renameValue) == "" {
			m.renameErr = "Name cannot be empty"
			return m, nil
		}
		target, id, name := m.renameTarget, m.renameID, m.renameValue
		return m, func() tea.Msg {
			var err error
			if target == renameWindow {
				err = m.client.RenameWindow(id, name)
			} else {
				err = m.client.RenameSession(id, name)
			}
			return renameMsg{err: err}
		}
	case "backspace":
		if m.renameValue != "" {
			_, size := utf8.DecodeLastRuneInString(m.renameValue)
			m.renameValue = m.renameValue[:len(m.renameValue)-size]
			m.renameErr = ""
		}
	default:
		if msg.Text != "" {
			m.renameValue += msg.Text
			m.renameErr = ""
		}
	}
	return m, nil
}

func (m Model) startMoveAnimation() (tea.Model, tea.Cmd) {
	if m.moveFrom == m.moveTo {
		m.resetMove()
		return m, nil
	}
	m.moveMode, m.moveAnimating, m.mouseDown = false, true, false
	m.moveFrame = m.moveFrom
	return m, tea.Tick(35*time.Millisecond, func(time.Time) tea.Msg { return moveTickMsg{} })
}

func (m Model) resetMove() Model {
	m.moveMode, m.moveAnimating, m.mouseDown = false, false, false
	m.moveSession, m.moveWindows = tmux.Session{}, nil
	m.moveFrom, m.moveTo, m.moveFrame = 0, 0, 0
	m.mouseDownIndex, m.mouseDownY = 0, 0
	m.mouseDownSession, m.mouseDownWindow = tmux.Session{}, tmux.Window{}
	m.windowScrollFrozen = false
	return m
}

func (m Model) handleMouseDown(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	if m.moveMode || m.moveAnimating || m.renameTarget != renameNone {
		return m, nil
	}
	if mouse.Y == 0 {
		return m.handleMouse(mouse)
	}
	if index := m.windowAt(mouse.Y); index >= 0 {
		if !m.windowScrollFrozen {
			start, _, _, _ := m.windowViewport()
			m.windowScrollStart = start
			m.windowScrollFrozen = true
		}
		m.windowCursor = index
		m.mouseDown = true
		m.mouseDownIndex = index
		m.mouseDownY = mouse.Y
		m.mouseDownSession = m.sessions[m.sessionCursor]
		m.mouseDownWindow = m.windows()[index]
		m = m.beginMove(m.mouseDownSession, m.windows(), index)
		m.moveMode = false
		return m, m.refreshPreview()
	}
	return m, nil
}

func (m Model) handleMouseMotion(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	if m.mouseDown {
		if mouse.Button != tea.MouseLeft {
			return m, nil
		}
		if !m.moveMode && mouse.Y != m.mouseDownY {
			m.moveMode = true
		}
		if m.moveMode {
			if index := m.windowAt(mouse.Y); index >= 0 {
				m.moveTo = index
			}
			return m, nil
		}
	}
	return m.handleMouse(mouse)
}

func (m Model) handleMouseRelease(tea.Mouse) (tea.Model, tea.Cmd) {
	if !m.mouseDown {
		return m, nil
	}
	if m.moveMode {
		return m.startMoveAnimation()
	}
	session, window := m.mouseDownSession, m.mouseDownWindow
	m = m.resetMove()
	return m, func() tea.Msg { return switchMsg{err: m.client.Switch(session, window)} }
}

func (m Model) handleMouse(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	if m.moveMode || m.moveAnimating || m.renameTarget != renameNone {
		return m, nil
	}
	if mouse.Y == 0 {
		if session := m.sessionAt(mouse.X); session >= 0 && session != m.sessionCursor {
			m.sessionCursor = session
			m.windowCursor = 0
			m.windowScrollFrozen = false
			return m, m.refreshPreview()
		}
	}
	if index := m.windowAt(mouse.Y); index >= 0 && index != m.windowCursor {
		if !m.windowScrollFrozen {
			start, _, _, _ := m.windowViewport()
			m.windowScrollStart = start
			m.windowScrollFrozen = true
		}
		m.windowCursor = index
		return m, m.refreshPreview()
	}
	return m, nil
}

type switchMsg struct{ err error }

func load(client tmux.Client) tea.Cmd {
	return func() tea.Msg {
		sessions, err := client.Sessions()
		return sessionsMsg{sessions, err}
	}
}

func resizeFloatingPane(client tmux.Client) tea.Cmd {
	if os.Getenv("EZMUX_FLOATING") != "1" {
		return nil
	}
	return func() tea.Msg { _ = client.ResizeFloatingPane(); return nil }
}

func (m Model) refreshPreview() tea.Cmd {
	_, window, ok := m.selection()
	if !ok {
		return nil
	}
	return func() tea.Msg { panes, err := m.client.Capture(window); return previewMsg{panes, err} }
}
func (m Model) windows() []tmux.Window {
	if m.sessionCursor < 0 || m.sessionCursor >= len(m.sessions) {
		return nil
	}
	return m.sessions[m.sessionCursor].Windows
}
func (m Model) selection() (tmux.Session, tmux.Window, bool) {
	windows := m.windows()
	if len(windows) == 0 {
		return tmux.Session{}, tmux.Window{}, false
	}
	return m.sessions[m.sessionCursor], windows[m.windowCursor], true
}
func wrap(value, length int) int {
	if length == 0 {
		return 0
	}
	if value < 0 {
		return length - 1
	}
	if value >= length {
		return 0
	}
	return value
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
