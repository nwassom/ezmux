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
		return m, resizeFloatingPane(m.client, popupWidth(), popupHeight())
	case sessionsMsg:
		if msg.requestID != m.sessionsRequest {
			return m, nil
		}
		m.sessionsLoading = false
		m.err, m.sessions = msg.err, msg.sessions
		if !m.initialized && msg.err == nil {
			m.selectInitial(msg.currentSessionID, msg.currentWindowID)
		} else {
			m.sessionCursor = min(m.sessionCursor, max(0, len(m.sessions)-1))
			m.windowCursor = min(m.windowCursor, max(0, len(m.windows())-1))
		}
		m.selectCreated()
		return m.refreshPreview()
	case previewMsg:
		if msg.requestID != m.previewRequest {
			return m, nil
		}
		m.preview = msg.panes
		m.previewErr = msg.err
	case resizeMsg:
		if msg.err != nil {
			m.resizeErr = msg.err.Error()
		} else {
			m.resizeErr = ""
		}
	case tickMsg:
		var commands []tea.Cmd
		if !m.sessionsLoading {
			var cmd tea.Cmd
			m, cmd = m.requestLoad(!m.initialized)
			commands = append(commands, cmd)
		}
		commands = append(commands, resizeFloatingPane(m.client, popupWidth(), popupHeight()), tea.Tick(350*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) }))
		return m, tea.Batch(commands...)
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
		return m.requestLoad(false)
	case createMsg:
		if msg.err != nil {
			m.renameErr = msg.err.Error()
			return m, nil
		}
		m.renameTarget, m.renameID, m.renameValue, m.renameErr = renameNone, "", "", ""
		m.createdTarget, m.createdID = msg.target, msg.id
		return m.requestLoad(false)
	case deleteMsg:
		m.deleteBusy = false
		if msg.err != nil {
			m.deleteErr = msg.err.Error()
			return m, nil
		}
		m = m.resetDelete()
		return m.requestLoad(false)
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
		m = m.resetMove()
		m.moveErr = ""
		if msg.err != nil {
			m.moveErr = msg.err.Error()
		}
		return m.requestLoad(false)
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
		if m.createMode {
			switch msg.String() {
			case "esc", "q", "ctrl+c":
				m.createMode = false
			case "s":
				m.createMode = false
				m = m.startRename(createSession, "")
			case "w":
				if m.sessionCursor >= 0 && m.sessionCursor < len(m.sessions) {
					m.createMode = false
					m = m.startRename(createWindow, m.sessions[m.sessionCursor].ID)
				}
			}
			return m, nil
		}
		if m.deleteMode {
			switch msg.String() {
			case "esc", "q", "ctrl+c":
				m.deleteMode = false
			case "s":
				if m.sessionCursor >= 0 && m.sessionCursor < len(m.sessions) {
					m.deleteMode = false
					session := m.sessions[m.sessionCursor]
					m = m.startDelete(deleteSession, session.ID, session.Name, false)
				}
			case "w":
				if session, window, ok := m.selection(); ok {
					m.deleteMode = false
					m = m.startDelete(deleteWindow, session.ID+":"+window.ID, window.Name, len(session.Windows) == 1)
				}
			}
			return m, nil
		}
		if m.deleteTarget != deleteNone {
			return m.handleDeleteKey(msg)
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
			m.selectSession(wrap(m.sessionCursor-1, len(m.sessions)))
			return m.refreshPreview()
		case "right", "l":
			m.selectSession(wrap(m.sessionCursor+1, len(m.sessions)))
			return m.refreshPreview()
		case "up", "k":
			m.windowScrollFrozen = false
			m.windowCursor = wrap(m.windowCursor-1, len(m.windows()))
			return m.refreshPreview()
		case "down", "j":
			m.windowScrollFrozen = false
			m.windowCursor = wrap(m.windowCursor+1, len(m.windows()))
			return m.refreshPreview()
		case "enter":
			if session, window, ok := m.selection(); ok {
				return m, func() tea.Msg { return switchMsg{err: m.client.Switch(session, window)} }
			}
		case "m":
			if session, _, ok := m.selection(); ok && len(m.windows()) > 1 {
				m.windowScrollFrozen = false
				m = m.beginMove(session, m.windows(), m.windowCursor)
			}
		case "c":
			m.createMode = true
		case "d":
			m.deleteMode = true
		case "w":
			if _, window, ok := m.selection(); ok {
				m = m.startRename(renameWindow, window.ID)
			}
		case "s":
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
					return m.refreshPreview()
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

func (m Model) startDelete(target deleteTarget, id, name string, lastWindow bool) Model {
	m.deleteMode, m.deleteTarget = false, target
	m.deleteID, m.deleteName = id, name
	m.deleteLastWindow, m.deleteBusy, m.deleteErr = lastWindow, false, ""
	return m
}

func (m Model) handleDeleteKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.deleteBusy {
		return m, nil
	}
	key := msg.String()
	if key == "esc" || key == "q" || key == "ctrl+c" || key == "n" {
		return m.resetDelete(), nil
	}
	if key != "enter" {
		return m, nil
	}
	target, id := m.deleteTarget, m.deleteID
	m.deleteBusy = true
	return m, func() tea.Msg {
		var err error
		if target == deleteSession {
			err = m.client.KillSession(id)
		} else {
			err = m.client.UnlinkWindow(id)
		}
		return deleteMsg{err: err}
	}
}

func (m Model) resetDelete() Model {
	m.deleteMode, m.deleteBusy = false, false
	m.deleteTarget, m.deleteID, m.deleteName = deleteNone, "", ""
	m.deleteLastWindow, m.deleteErr = false, ""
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
		if target == createSession || target == createWindow {
			return m, func() tea.Msg {
				var createdID string
				var err error
				if target == createSession {
					createdID, err = m.client.NewSession(name)
				} else {
					createdID, err = m.client.NewWindow(id, name)
				}
				return createMsg{target: target, id: createdID, err: err}
			}
		}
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
		m = m.resetMove()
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
	if m.moveMode || m.moveAnimating || m.createMode || m.deleteMode || m.deleteTarget != deleteNone || m.renameTarget != renameNone {
		return m, nil
	}
	if mouse.Y == 0 {
		return m.handleMouse(mouse)
	}
	if index := m.windowAt(mouse.Y); index >= 0 {
		if !m.windowScrollFrozen {
			start, _, _ := m.windowViewport()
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
		return m.refreshPreview()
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
	if m.moveMode || m.moveAnimating || m.createMode || m.deleteMode || m.deleteTarget != deleteNone || m.renameTarget != renameNone {
		return m, nil
	}
	if mouse.Y == 0 {
		if session := m.sessionAt(mouse.X); session >= 0 && session != m.sessionCursor {
			m.selectSession(session)
			return m.refreshPreview()
		}
	}
	if index := m.windowAt(mouse.Y); index >= 0 && index != m.windowCursor {
		if !m.windowScrollFrozen {
			start, _, _ := m.windowViewport()
			m.windowScrollStart = start
			m.windowScrollFrozen = true
		}
		m.windowCursor = index
		return m.refreshPreview()
	}
	return m, nil
}

type switchMsg struct{ err error }

func load(client tmux.Client, requestID uint64, initial bool) tea.Cmd {
	return func() tea.Msg {
		sessions, err := client.Sessions()
		message := sessionsMsg{requestID: requestID, sessions: sessions, err: err}
		if initial && err == nil {
			message.currentSessionID, message.currentWindowID, _ = client.CurrentSelection()
		}
		return message
	}
}

func (m Model) requestLoad(initial bool) (Model, tea.Cmd) {
	m.sessionsRequest++
	m.sessionsLoading = true
	return m, load(m.client, m.sessionsRequest, initial)
}

func popupWidth() string {
	return envOr("EZMUX_POPUP_WIDTH", "85%")
}

func popupHeight() string {
	return envOr("EZMUX_POPUP_HEIGHT", "80%")
}

func resizeFloatingPane(client tmux.Client, width, height string) tea.Cmd {
	if os.Getenv("EZMUX_FLOATING") != "1" {
		return nil
	}
	return func() tea.Msg { return resizeMsg{err: client.ResizeFloatingPane(width, height)} }
}

func (m Model) refreshPreview() (tea.Model, tea.Cmd) {
	_, window, ok := m.selection()
	if !ok {
		m.previewRequest++
		return m, nil
	}
	m.previewRequest++
	if m.originWindowID != "" && window.ID == m.originWindowID {
		m.preview, m.previewErr = nil, nil
		return m, nil
	}
	requestID := m.previewRequest
	return m, func() tea.Msg {
		panes, err := m.client.Capture(window)
		return previewMsg{requestID: requestID, panes: panes, err: err}
	}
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
func (m *Model) selectCreated() {
	for i, session := range m.sessions {
		if m.createdTarget == createSession && session.ID == m.createdID {
			m.sessionCursor, m.windowCursor = i, 0
			m.rememberWindow()
			m.createdTarget, m.createdID = renameNone, ""
			m.windowScrollFrozen = false
			return
		}
		for j, window := range session.Windows {
			if m.createdTarget == createWindow && window.ID == m.createdID {
				m.sessionCursor, m.windowCursor = i, j
				m.rememberWindow()
				m.createdTarget, m.createdID = renameNone, ""
				m.windowScrollFrozen = false
				return
			}
		}
	}
}

func (m *Model) selectSession(index int) {
	m.rememberWindow()
	m.sessionCursor, m.windowCursor = index, 0
	if index >= 0 && index < len(m.sessions) {
		if selectedID := m.sessionWindows[m.sessions[index].ID]; selectedID != "" {
			for i, window := range m.windows() {
				if window.ID == selectedID {
					m.windowCursor = i
					break
				}
			}
		}
	}
	m.windowScrollFrozen = false
}

func (m *Model) rememberWindow() {
	if m.sessionCursor < 0 || m.sessionCursor >= len(m.sessions) {
		return
	}
	windows := m.windows()
	if m.windowCursor < 0 || m.windowCursor >= len(windows) {
		return
	}
	if m.sessionWindows == nil {
		m.sessionWindows = make(map[string]string)
	}
	m.sessionWindows[m.sessions[m.sessionCursor].ID] = windows[m.windowCursor].ID
}

func (m *Model) selectInitial(sessionID, windowID string) {
	m.initialized = true
	m.originWindowID = windowID
	if sessionID != "" {
		for i, session := range m.sessions {
			if session.ID == sessionID {
				m.sessionCursor = i
				break
			}
		}
	}
	m.windowCursor = 0
	if windowID != "" {
		for i, window := range m.windows() {
			if window.ID == windowID {
				m.windowCursor = i
				m.rememberWindow()
				return
			}
		}
	}
	for i, window := range m.windows() {
		if window.Active {
			m.windowCursor = i
			break
		}
	}
	m.rememberWindow()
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
