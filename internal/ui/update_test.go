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

	updated, cmd = m.Update(tea.MouseMotionMsg{X: 50, Y: 4})
	m = updated.(Model)
	if m.windowCursor != 1 || !m.windowScrollFrozen || cmd == nil {
		t.Fatalf("hover did not select window and preview it: window=%d frozen=%v cmd=%v", m.windowCursor, m.windowScrollFrozen, cmd)
	}
	updated, cmd = m.Update(tea.MouseMotionMsg{X: 51, Y: 4})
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
	updated, cmd = m.Update(tea.MouseClickMsg{X: 50, Y: 4, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.windowCursor != 1 || !m.mouseDown || cmd == nil {
		t.Fatalf("window press did not start click tracking: cursor=%d down=%v cmd=%v", m.windowCursor, m.mouseDown, cmd)
	}
	updated, cmd = m.Update(tea.MouseReleaseMsg{X: 50, Y: 4, Button: tea.MouseLeft})
	m = updated.(Model)
	if m.mouseDown || cmd == nil {
		t.Fatalf("window click release did not switch: down=%v cmd=%v", m.mouseDown, cmd)
	}
}

func TestRenameWindowEditsAndSchedulesSave(t *testing.T) {
	m := Model{sessions: []tmux.Session{{ID: "$1", Windows: []tmux.Window{{ID: "@1", Name: "shell"}}}}}
	updated, cmd := m.Update(tea.KeyPressMsg{Text: ",", Code: ','})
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
	updated, _ := m.Update(tea.KeyPressMsg{Text: "$", Code: '$'})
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
