package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/nwassom/ezmux/internal/tmux"
)

func TestNavigation(t *testing.T) {
	m := Model{sessions: []tmux.Session{{ID: "$1", Windows: []tmux.Window{{Index: 0}, {Index: 2}}}, {ID: "$2", Windows: []tmux.Window{{Index: 1}}}}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "l", Code: 'l'})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.windowCursor != 0 {
		t.Fatalf("right navigation: session=%d window=%d", m.sessionCursor, m.windowCursor)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "0", Code: '0'})
	m = updated.(Model)
	if m.windowCursor != 0 {
		t.Fatalf("number selection moved to %d", m.windowCursor)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "h", Code: 'h'})
	m = updated.(Model)
	if m.sessionCursor != 0 || m.windowCursor != 0 {
		t.Fatalf("left navigation: session=%d window=%d", m.sessionCursor, m.windowCursor)
	}
}

func TestNavigationRemembersWindowPerSession(t *testing.T) {
	m := Model{sessions: []tmux.Session{
		{ID: "$1", Windows: []tmux.Window{{ID: "@1", Index: 0}, {ID: "@2", Index: 1}, {ID: "@3", Index: 2}}},
		{ID: "$2", Windows: []tmux.Window{{ID: "@4", Index: 0}, {ID: "@5", Index: 1}}},
	}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "l", Code: 'l'})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.windowCursor != 0 {
		t.Fatalf("first visit should use first window: session=%d window=%d", m.sessionCursor, m.windowCursor)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "h", Code: 'h'})
	m = updated.(Model)
	if m.sessionCursor != 0 || m.windowCursor != 1 {
		t.Fatalf("return did not restore first session window: session=%d window=%d", m.sessionCursor, m.windowCursor)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "l", Code: 'l'})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.windowCursor != 1 {
		t.Fatalf("return did not restore second session window: session=%d window=%d", m.sessionCursor, m.windowCursor)
	}
}

func TestInitialLoadSelectsTmuxCurrentSessionAndWindow(t *testing.T) {
	m := Model{sessionsRequest: 1}
	updated, _ := m.Update(sessionsMsg{
		requestID:        1,
		currentSessionID: "$2",
		currentWindowID:  "@3",
		sessions: []tmux.Session{
			{ID: "$1", Windows: []tmux.Window{{ID: "@1"}, {ID: "@2", Active: true}}},
			{ID: "$2", Windows: []tmux.Window{{ID: "@3"}, {ID: "@4", Active: true}}},
		},
	})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.windowCursor != 0 {
		t.Fatalf("initial selection = session %d, window %d; want session 1, window 0", m.sessionCursor, m.windowCursor)
	}
	m = Model{sessionsRequest: 1}
	updated, _ = m.Update(sessionsMsg{
		requestID:        1,
		currentSessionID: "$2",
		currentWindowID:  "@missing",
		sessions: []tmux.Session{
			{ID: "$1", Windows: []tmux.Window{{ID: "@1"}}},
			{ID: "$2", Windows: []tmux.Window{{ID: "@3"}, {ID: "@4", Active: true}}},
		},
	})
	m = updated.(Model)
	if m.windowCursor != 1 {
		t.Fatalf("missing current window did not fall back to active window: %d", m.windowCursor)
	}
}

func TestWindowResizeReflowsView(t *testing.T) {
	m := Model{sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Index: 1, Name: "shell"}}}}}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(Model)
	if m.width != 100 || m.height != 40 || strings.Count(m.View().Content, "\n") != 39 {
		t.Fatalf("large layout did not reflow: %dx%d", m.width, m.height)
	}

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	m = updated.(Model)
	if m.width != 50 || m.height != 16 || strings.Count(m.View().Content, "\n") != 15 {
		t.Fatalf("small layout did not reflow: %dx%d", m.width, m.height)
	}
}

func TestFloatingPaneFollowsTerminalResize(t *testing.T) {
	t.Setenv("EZMUX_FLOATING", "1")
	_, cmd := (Model{}).Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	if cmd == nil {
		t.Fatal("floating pane resize was not scheduled")
	}
}

func TestFloatingPaneResizeIsPolledWithoutWindowSizeEvent(t *testing.T) {
	t.Setenv("EZMUX_FLOATING", "1")
	_, cmd := (Model{}).Update(tickMsg{})
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 3 {
		t.Fatalf("poll scheduled %d commands, want session load, floating-pane resize, and next poll", len(batch))
	}
}

func TestOutdatedRefreshResultsAreIgnored(t *testing.T) {
	m := Model{
		sessionsRequest: 2,
		sessions:        []tmux.Session{{ID: "$1", Name: "current"}},
		previewRequest:  2,
		preview:         []tmux.PanePreview{{Content: "current preview"}},
	}
	updated, _ := m.Update(sessionsMsg{requestID: 1, sessions: []tmux.Session{{ID: "$2", Name: "stale"}}})
	m = updated.(Model)
	updated, _ = m.Update(previewMsg{requestID: 1, panes: []tmux.PanePreview{{Content: "stale preview"}}})
	m = updated.(Model)
	if len(m.sessions) != 1 || m.sessions[0].Name != "current" || m.preview[0].Content != "current preview" {
		t.Fatalf("stale refresh replaced current state: %#v", m)
	}
}

func TestInitialLoadDoesNotRaceWithPollingAndSelectsInvokingWindow(t *testing.T) {
	m := New()
	updated, _ := m.Update(tickMsg{})
	m = updated.(Model)
	if m.sessionsRequest != 1 || !m.sessionsLoading {
		t.Fatalf("poll started before initial load completed: request=%d loading=%v", m.sessionsRequest, m.sessionsLoading)
	}

	updated, _ = m.Update(sessionsMsg{
		requestID:        m.sessionsRequest,
		currentSessionID: "$2",
		currentWindowID:  "@3",
		sessions: []tmux.Session{
			{ID: "$1", Windows: []tmux.Window{{ID: "@1", Active: true}}},
			{ID: "$2", Windows: []tmux.Window{{ID: "@2"}, {ID: "@3"}}},
		},
	})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.windowCursor != 1 || !m.initialized {
		t.Fatalf("initial selection = session %d, window %d, initialized %v", m.sessionCursor, m.windowCursor, m.initialized)
	}
}

func TestPreviewIsHiddenForTheWindowHostingThePopup(t *testing.T) {
	m := Model{width: 80, height: 24, sessionsRequest: 1}
	updated, _ := m.Update(sessionsMsg{
		requestID:       1,
		currentWindowID: "@host",
		sessions: []tmux.Session{{
			ID: "$1", Name: "work",
			Windows: []tmux.Window{{ID: "@host", Name: "work", Active: true}, {ID: "@logs", Name: "logs"}},
		}},
	})
	m = updated.(Model)
	view := m.View().Content
	if !strings.Contains(view, "PREVIEW — work") || !strings.Contains(view, "Current window · preview paused") ||
		!strings.Contains(view, "╭") || !strings.Contains(view, "╰") || strings.Contains(view, "Pane 0 ·") {
		t.Fatalf("host window does not use the fixed preview placeholder: %q", view)
	}
	if !strings.Contains(view, "NAVIGATE") || !strings.Contains(view, "ACTIONS") {
		t.Fatalf("host preview placeholder hid the menu: %q", view)
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	m = updated.(Model)
	if cmd == nil || !strings.Contains(m.View().Content, "PREVIEW — logs") {
		t.Fatal("selecting another window did not restore its preview")
	}

	m.windowCursor = 0
	for _, test := range []struct {
		name   string
		apply  func(*Model)
		expect string
	}{
		{"create choices", func(m *Model) { m.createMode = true }, "New window in work"},
		{"delete choices", func(m *Model) { m.deleteMode = true }, "Delete session"},
		{"delete warning", func(m *Model) {
			m.deleteTarget, m.deleteName, m.deleteLastWindow = deleteWindow, "work", true
		}, "confirming also ends the session"},
		{"rename editor", func(m *Model) { m.renameTarget = createSession }, "New Name"},
	} {
		m.createMode, m.deleteMode = false, false
		m.deleteTarget, m.deleteName, m.deleteLastWindow = deleteNone, "", false
		m.renameTarget = renameNone
		test.apply(&m)
		if !strings.Contains(m.View().Content, test.expect) {
			t.Errorf("%s panel was hidden on the host window: %q", test.name, m.View().Content)
		}
	}
}

func TestMouseHoverSelectsSessionAndWindowPreview(t *testing.T) {
	m := Model{
		width: 100, height: 20,
		sessions: []tmux.Session{
			{Name: "first", Windows: []tmux.Window{{Index: 0, Name: "shell"}}},
			{Name: "second", Windows: []tmux.Window{{Index: 1, Name: "logs"}, {Index: 2, Name: "editor"}}},
		},
	}
	updated, cmd := m.Update(tea.MouseMotionMsg{X: 50, Y: 0})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.windowCursor != 0 || cmd == nil {
		t.Fatalf("hover did not select session and refresh its preview: session=%d window=%d cmd=%v", m.sessionCursor, m.windowCursor, cmd)
	}

	updated, cmd = m.Update(tea.MouseMotionMsg{X: 50, Y: 3})
	m = updated.(Model)
	if m.windowCursor != 1 || !m.windowScrollFrozen || cmd == nil {
		t.Fatalf("hover did not select window and preview it: window=%d frozen=%v cmd=%v", m.windowCursor, m.windowScrollFrozen, cmd)
	}
	updated, cmd = m.Update(tea.MouseMotionMsg{X: 51, Y: 3})
	m = updated.(Model)
	if m.windowCursor != 1 || cmd != nil {
		t.Fatalf("hover moved the row under the pointer or refreshed redundantly: window=%d cmd=%v", m.windowCursor, cmd)
	}
}

func TestMouseClickSelectsSessionAndSwitchesWindow(t *testing.T) {
	m := Model{
		width: 100, height: 20,
		sessions: []tmux.Session{
			{Name: "first", Windows: []tmux.Window{{ID: "@1", Index: 0, Name: "shell"}}},
			{Name: "second", ID: "$2", Windows: []tmux.Window{{ID: "@2", Index: 1, Name: "logs"}, {ID: "@3", Index: 2, Name: "editor"}}},
		},
	}
	updated, cmd := m.Update(tea.MouseClickMsg{X: 50, Y: 0, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.sessionCursor != 1 || cmd == nil {
		t.Fatalf("click did not select session: cursor=%d cmd=%v", m.sessionCursor, cmd)
	}
	updated, cmd = m.Update(tea.MouseClickMsg{X: 50, Y: 3, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.windowCursor != 1 || !m.mouseDown || cmd == nil {
		t.Fatalf("window press did not start click tracking: cursor=%d down=%v cmd=%v", m.windowCursor, m.mouseDown, cmd)
	}
	updated, cmd = m.Update(tea.MouseReleaseMsg{X: 50, Y: 3, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.mouseDown || cmd == nil {
		t.Fatalf("window click release did not switch: down=%v cmd=%v", m.mouseDown, cmd)
	}
}

func TestRenameWindowEditsAndSchedulesSave(t *testing.T) {
	m := Model{sessions: []tmux.Session{{ID: "$1", Windows: []tmux.Window{{ID: "@1", Name: "shell"}}}}}
	updated, cmd := m.Update(tea.KeyPressMsg{Text: "w", Code: 'w'})
	m = updated.(Model)
	if m.renameTarget != renameWindow || m.renameID != "@1" || m.renameValue != "" || cmd != nil {
		t.Fatalf("rename window did not open with a blank name: %#v", m)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "café"})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m = updated.(Model)
	if m.renameValue != "caf" {
		t.Fatalf("rename editor input = %q, want caf", m.renameValue)
	}
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil || m.renameValue != "caf" || m.renameTarget != renameWindow {
		t.Fatalf("enter did not schedule save: %#v", m)
	}
	updated, cmd = m.Update(renameMsg{})
	m = updated.(Model)
	if m.renameTarget != renameNone || cmd == nil {
		t.Fatalf("successful rename did not close editor and refresh: %#v", m)
	}
}

func TestRenameSessionAndEmptyNameValidation(t *testing.T) {
	m := Model{sessions: []tmux.Session{{ID: "$1", Name: "work", Windows: []tmux.Window{{ID: "@1", Name: "shell"}}}}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	m = updated.(Model)
	if m.renameTarget != renameSession || m.renameID != "$1" || m.renameValue != "" {
		t.Fatalf("rename session did not open with a blank name: %#v", m)
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd != nil || m.renameErr == "" || m.renameTarget != renameSession {
		t.Fatalf("empty session name was not rejected: %#v", m)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.renameTarget != renameNone {
		t.Fatalf("escape did not cancel rename: %#v", m)
	}
}

func TestCreateSessionFlowSelectsNewSessionWithoutLeavingPopup(t *testing.T) {
	m := Model{sessions: []tmux.Session{{ID: "$1", Name: "work", Windows: []tmux.Window{{ID: "@1"}}}}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "c", Code: 'c'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	m = updated.(Model)
	if m.renameTarget != createSession {
		t.Fatalf("create session editor target = %v", m.renameTarget)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "scratch"})
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil || m.renameTarget != createSession {
		t.Fatal("enter did not schedule session creation")
	}
	updated, cmd = m.Update(createMsg{target: createSession, id: "$2"})
	m = updated.(Model)
	if cmd == nil || m.renameTarget != renameNone || m.createdID != "$2" {
		t.Fatalf("successful create did not refresh: %#v", m)
	}
	updated, _ = m.Update(sessionsMsg{requestID: m.sessionsRequest, sessions: []tmux.Session{
		{ID: "$1", Name: "work", Windows: []tmux.Window{{ID: "@1"}}},
		{ID: "$2", Name: "scratch", Windows: []tmux.Window{{ID: "@2"}}},
	}})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.createdID != "" || m.renameTarget != renameNone {
		t.Fatalf("new session was not selected in popup: %#v", m)
	}
}

func TestCreateWindowFlowTargetsHighlightedSession(t *testing.T) {
	m := Model{
		sessionCursor: 1,
		sessions: []tmux.Session{
			{ID: "$1", Windows: []tmux.Window{{ID: "@1"}}},
			{ID: "$2", Windows: []tmux.Window{{ID: "@2"}}},
		},
	}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "c", Code: 'c'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "w", Code: 'w'})
	m = updated.(Model)
	if m.renameTarget != createWindow || m.renameID != "$2" {
		t.Fatalf("create window did not target highlighted session: %#v", m)
	}
	updated, _ = m.Update(tea.KeyPressMsg{Text: "logs"})
	m = updated.(Model)
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("enter did not schedule window creation")
	}
	updated, cmd = m.Update(createMsg{target: createWindow, id: "@3"})
	m = updated.(Model)
	if cmd == nil || m.createdID != "@3" {
		t.Fatalf("successful create did not refresh: %#v", m)
	}
	updated, _ = m.Update(sessionsMsg{requestID: m.sessionsRequest, sessions: []tmux.Session{
		{ID: "$1", Windows: []tmux.Window{{ID: "@1"}}},
		{ID: "$2", Windows: []tmux.Window{{ID: "@2"}, {ID: "@3"}}},
	}})
	m = updated.(Model)
	if m.sessionCursor != 1 || m.windowCursor != 1 || m.createdID != "" {
		t.Fatalf("new window was not selected in popup: session=%d window=%d", m.sessionCursor, m.windowCursor)
	}
}

func TestCreateChoiceIgnoresUnrecognizedKey(t *testing.T) {
	m := Model{createMode: true}
	updated, cmd := m.Update(tea.KeyPressMsg{Text: "x", Code: 'x'})
	m = updated.(Model)
	if !m.createMode || m.renameTarget != renameNone || cmd != nil {
		t.Fatalf("unrecognized key dismissed create choices: %#v", m)
	}
}

func TestDeleteSessionRequiresConfirmation(t *testing.T) {
	m := Model{sessions: []tmux.Session{{ID: "$1", Name: "work", Windows: []tmux.Window{{ID: "@1"}}}}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	m = updated.(Model)
	if m.deleteTarget != deleteSession || m.deleteID != "$1" {
		t.Fatalf("delete session target = %#v", m)
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil || !m.deleteBusy {
		t.Fatal("Enter did not schedule session deletion")
	}
	updated, cmd = m.Update(deleteMsg{})
	m = updated.(Model)
	if cmd == nil || m.deleteTarget != deleteNone || m.deleteBusy {
		t.Fatalf("successful delete did not close confirmation and refresh: %#v", m)
	}
}

func TestDeleteWindowTargetsSelectedSession(t *testing.T) {
	m := Model{windowCursor: 1, sessions: []tmux.Session{{ID: "$1", Windows: []tmux.Window{{ID: "@1"}, {ID: "@2", Name: "logs"}}}}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "w", Code: 'w'})
	m = updated.(Model)
	if m.deleteTarget != deleteWindow || m.deleteID != "$1:@2" || m.deleteLastWindow {
		t.Fatalf("delete window target = %#v", m)
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil || !m.deleteBusy {
		t.Fatal("Enter did not schedule window deletion")
	}
}

func TestDeleteLastWindowNeedsStrongConfirmation(t *testing.T) {
	m := Model{width: 100, height: 24, sessions: []tmux.Session{{ID: "$1", Name: "work", Windows: []tmux.Window{{ID: "@1", Name: "only"}}}}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "w", Code: 'w'})
	m = updated.(Model)
	if m.deleteTarget != deleteWindow || m.deleteID != "$1:@1" || !m.deleteLastWindow || !strings.Contains(m.View().Content, "also ends the session") {
		t.Fatalf("last-window warning is missing: %#v", m)
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Text: "y", Code: 'y'})
	m = updated.(Model)
	if cmd != nil || m.deleteTarget != deleteWindow {
		t.Fatal("non-Enter key unexpectedly deleted the last window")
	}
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil || !m.deleteBusy {
		t.Fatal("Enter did not schedule last-window deletion")
	}
	updated, cmd = m.Update(deleteMsg{})
	m = updated.(Model)
	if cmd == nil || m.deleteTarget != deleteNone {
		t.Fatalf("successful delete did not refresh: %#v", m)
	}
}

func TestDeleteConfirmationCanBeCancelledWithEscape(t *testing.T) {
	m := Model{sessions: []tmux.Session{{ID: "$1", Name: "work", Windows: []tmux.Window{{ID: "@1", Name: "only"}}}}}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	updated, _ = updated.(Model).Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	updated, cmd := updated.(Model).Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if cmd != nil || m.deleteTarget != deleteNone || m.deleteMode {
		t.Fatalf("escape did not cancel deletion: %#v", m)
	}
}

func TestKeyboardWindowMovePreviewsThenAnimates(t *testing.T) {
	m := Model{
		width: 100, height: 20, windowCursor: 1,
		sessions: []tmux.Session{{ID: "$1", Windows: []tmux.Window{{ID: "@1", Name: "one"}, {ID: "@2", Name: "two"}, {ID: "@3", Name: "three"}}}},
	}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "m", Code: 'm'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	m = updated.(Model)
	if !m.moveMode || m.moveFrom != 1 || m.moveTo != 2 {
		t.Fatalf("keyboard move target = mode:%v from:%d to:%d", m.moveMode, m.moveFrom, m.moveTo)
	}
	if got := []string{m.displayWindows()[0].Name, m.displayWindows()[1].Name, m.displayWindows()[2].Name}; strings.Join(got, ",") != "one,two,three" {
		t.Fatalf("move mode changed the list before commit: %v", got)
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if !m.moveAnimating || m.moveFrame != 1 || cmd == nil {
		t.Fatalf("enter did not start move animation: %#v", m)
	}
	updated, _ = m.Update(moveTickMsg{})
	m = updated.(Model)
	if m.moveFrame != 2 || strings.Join([]string{m.displayWindows()[0].Name, m.displayWindows()[1].Name, m.displayWindows()[2].Name}, ",") != "one,three,two" {
		t.Fatalf("animation frame = %d, want 2", m.moveFrame)
	}
	_, cmd = m.Update(moveTickMsg{})
	if cmd == nil {
		t.Fatal("completed animation did not schedule the tmux move")
	}
}

func TestKeyboardWindowMoveCanCancel(t *testing.T) {
	m := Model{
		sessions: []tmux.Session{{ID: "$1", Windows: []tmux.Window{{ID: "@1", Name: "one"}, {ID: "@2", Name: "two"}}}},
	}
	updated, _ := m.Update(tea.KeyPressMsg{Text: "m", Code: 'm'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Text: "j", Code: 'j'})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = updated.(Model)
	if m.moveMode || m.moveAnimating || m.displayWindows()[0].Name != "one" {
		t.Fatalf("cancel did not restore original window order: %#v", m)
	}
}

func TestMoveResultExitsMoveMode(t *testing.T) {
	m := Model{
		moveMode: true, moveAnimating: true, moveFrom: 0, moveTo: 1, moveFrame: 1,
		moveWindows: []tmux.Window{{ID: "@1"}, {ID: "@2"}},
		sessions:    []tmux.Session{{ID: "$1", Windows: []tmux.Window{{ID: "@2"}, {ID: "@1"}}}},
	}
	updated, cmd := m.Update(moveResultMsg{})
	m = updated.(Model)
	if m.moveMode || m.moveAnimating || m.moveWindows != nil || m.windowCursor != 1 || cmd == nil {
		t.Fatalf("move result did not finish move mode: %#v", m)
	}
}

func TestMoveToCurrentPositionExitsMoveMode(t *testing.T) {
	m := Model{
		moveMode: true, moveFrom: 1, moveTo: 1,
		moveWindows: []tmux.Window{{ID: "@1"}, {ID: "@2"}},
	}
	updated, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = updated.(Model)
	if m.moveMode || m.moveAnimating || m.moveWindows != nil || cmd != nil {
		t.Fatalf("no-op move did not exit move mode: %#v", m)
	}
}

func TestMouseDragReordersAndClickWithoutDragStillSwitches(t *testing.T) {
	m := Model{
		width: 100, height: 20,
		sessions: []tmux.Session{{ID: "$1", Windows: []tmux.Window{{ID: "@1", Name: "one"}, {ID: "@2", Name: "two"}, {ID: "@3", Name: "three"}}}},
	}
	updated, _ := m.Update(tea.MouseClickMsg{X: 50, Y: 2, Button: tea.MouseLeft})
	m = updated.(Model)
	updated, _ = m.Update(tea.MouseMotionMsg{X: 50, Y: 4, Button: tea.MouseLeft})
	m = updated.(Model)
	if !m.moveMode || m.moveFrom != 0 || m.moveTo != 2 || strings.Join([]string{m.displayWindows()[0].Name, m.displayWindows()[1].Name, m.displayWindows()[2].Name}, ",") != "one,two,three" {
		t.Fatalf("drag target = mode:%v from:%d to:%d", m.moveMode, m.moveFrom, m.moveTo)
	}
	updated, cmd := m.Update(tea.MouseReleaseMsg{X: 50, Y: 4, Button: tea.MouseLeft})
	m = updated.(Model)
	if !m.moveAnimating || cmd == nil {
		t.Fatalf("drag release did not start move animation: %#v", m)
	}
}
