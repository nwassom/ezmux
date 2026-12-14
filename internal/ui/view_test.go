package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nwassom/ezmux/internal/tmux"
)

func TestViewKeepsGeometryWhileChangingWindows(t *testing.T) {
	m := Model{
		width: 80, height: 24,
		sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Index: 0, Name: "shell"}, {Index: 1, Name: "logs"}}}},
	}
	first := strings.Split(m.View().Content, "\n")
	m.windowCursor = 1
	second := strings.Split(m.View().Content, "\n")
	if len(first) != len(second) {
		t.Fatalf("view height changed from %d to %d", len(first), len(second))
	}
	if !strings.Contains(m.View().Content, "work") {
		t.Fatal("session name is missing from the view")
	}
}

func TestViewCentersSelectedWindowAndShowsItsPreview(t *testing.T) {
	m := Model{
		width: 80, height: 20,
		preview: []tmux.PanePreview{
			{Pane: tmux.Pane{Index: 0, Command: "bash", Active: true, Width: 60, Height: 10}, Content: "current terminal output"},
			{Pane: tmux.Pane{Index: 1, Command: "vim", Left: 60, Width: 40, Height: 10}, Content: "second pane output"},
		},
		sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Index: 0, Name: "shell"}, {Index: 1, Name: "logs"}}}},
	}
	view := m.View()
	lines := strings.Split(view.Content, "\n")
	if view.BackgroundColor == nil {
		t.Fatal("view has no opaque background color")
	}
	if view.MouseMode != tea.MouseModeAllMotion {
		t.Fatal("view does not enable mouse hover and clicks")
	}
	if !strings.Contains(lines[0], "work") || !strings.Contains(lines[1], "WINDOWS") || !strings.Contains(lines[6], "PREVIEW") {
		t.Fatalf("session/window headings are missing: %q", lines)
	}
	if strings.Contains(lines[0], "1  work") {
		t.Fatalf("session tab includes a confusing ordinal: %q", lines[0])
	}
	if !strings.Contains(lines[3], "shell") || !strings.Contains(lines[6], "PREVIEW — shell") || !strings.Contains(view.Content, "Pane 0 · bash") || !strings.Contains(view.Content, "Pane 1 · vim") || !strings.Contains(view.Content, "current terminal output") || !strings.Contains(view.Content, "second pane output") {
		t.Fatalf("selected window or terminal preview is missing: %q", view.Content)
	}
	if !strings.Contains(view.Content, "╭") || !strings.Contains(view.Content, "╰") || !strings.Contains(view.Content, "│") {
		t.Fatal("preview panel border is missing")
	}
}

func TestScalePaneKeepsSideBySidePositions(t *testing.T) {
	left := scalePane(tmux.Pane{Left: 0, Top: 0, Width: 60, Height: 30}, 100, 30, 80, 10)
	right := scalePane(tmux.Pane{Left: 60, Top: 0, Width: 40, Height: 30}, 100, 30, 80, 10)
	if left.left != 0 || left.right != 48 || right.left != 48 || right.right != 80 || left.top != right.top || left.bottom != right.bottom {
		t.Fatalf("side-by-side pane bounds overlap or shift: left=%+v right=%+v", left, right)
	}
	top := scalePane(tmux.Pane{Left: 0, Top: 0, Width: 100, Height: 30}, 100, 51, 80, 10)
	bottom := scalePane(tmux.Pane{Left: 0, Top: 31, Width: 100, Height: 20}, 100, 51, 80, 10)
	if top.top != 0 || top.bottom != 5 || bottom.top != 6 || bottom.bottom != 10 {
		t.Fatalf("stacked pane bounds overlap or shift: top=%+v bottom=%+v", top, bottom)
	}
}

func TestWindowNamesAlignAcrossSelectedRows(t *testing.T) {
	m := Model{
		width: 100, height: 20,
		sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Index: 1, Name: "opencodeclear"}, {Index: 2, Name: "Hello World"}}}},
	}
	lines := strings.Split(m.View().Content, "\n")
	selectedLine, otherLine := ansi.Strip(lines[3]), ansi.Strip(lines[4])
	selectedAt, otherAt := strings.Index(selectedLine, "opencodeclear"), strings.Index(otherLine, "Hello World")
	if selectedAt < 0 || otherAt < 0 {
		t.Fatalf("window labels missing: %q / %q", selectedLine, otherLine)
	}
	selectedName := lipgloss.Width(selectedLine[:selectedAt])
	otherName := lipgloss.Width(otherLine[:otherAt])
	if selectedName < 0 || selectedName != otherName {
		t.Fatalf("window names have different horizontal offsets: selected=%d other=%d\nselected: %q\nother: %q", selectedName, otherName, selectedLine, otherLine)
	}
}

func TestRenameEditorUsesPreviewPanel(t *testing.T) {
	m := Model{
		width: 80, height: 20,
		renameTarget: renameWindow, renameValue: "new name",
		sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Index: 0, Name: "shell"}}}},
	}
	lines := strings.Split(m.View().Content, "\n")
	if !strings.Contains(lines[6], "RENAME WINDOW") || !strings.Contains(m.View().Content, "New Name: new name") || !strings.Contains(m.View().Content, "Enter save") {
		t.Fatalf("rename prompt is not visible in the preview panel: %q", m.View().Content)
	}
}

func TestViewShowsBrightChoicesAndHidesOnlyGuidance(t *testing.T) {
	m := Model{createMode: true, width: 80, height: 24, sessions: []tmux.Session{{Name: "work"}}}
	view := m.View().Content
	for _, hint := range []string{"CREATE", "w", "New window in work", "s", "New session", "Esc back"} {
		if !strings.Contains(view, hint) {
			t.Fatalf("view does not show %q during create: %q", hint, view)
		}
	}
	for _, hint := range []string{"←/→ sessions", "c create", "s rename session"} {
		if strings.Contains(view, hint) {
			t.Fatalf("create menu repeats main guidance %q: %q", hint, view)
		}
	}
	m.theme.hintsOff = true
	view = m.View().Content
	for _, hint := range []string{"←/→ sessions", "Esc back"} {
		if strings.Contains(view, hint) {
			t.Fatalf("guidance %q remains visible when disabled: %q", hint, view)
		}
	}
	for _, choice := range []string{"New window in work", "New session"} {
		if !strings.Contains(view, choice) {
			t.Fatalf("choice %q hidden with guidance disabled: %q", choice, view)
		}
	}
	m.createMode = false
	m.theme.hintsOff = false
	view = m.View().Content
	for _, hint := range []string{"NAVIGATE", "ACTIONS", "RENAME", "c", "Create", "d", "Delete", "m", "Move", "s", "Session", "w", "Window"} {
		if !strings.Contains(view, hint) {
			t.Fatalf("main menu does not show %q: %q", hint, view)
		}
	}
	m.deleteMode = true
	view = m.View().Content
	for _, hint := range []string{"DELETE", "s", "Delete session", "w", "Remove window", "Esc back"} {
		if !strings.Contains(view, hint) {
			t.Fatalf("delete choices do not show %q: %q", hint, view)
		}
	}
}

func TestHintsOffKeepsSafetyWarningsAndErrors(t *testing.T) {
	m := Model{
		width: 80, height: 20,
		theme:        viewTheme{hintsOff: true},
		deleteTarget: deleteWindow, deleteName: "last", deleteLastWindow: true,
		deleteErr: "permission denied", resizeErr: "pane gone",
		sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Name: "last"}}}},
	}
	view := m.View().Content
	for _, text := range []string{"last window; confirming also ends the session.", "permission denied", "Resize failed: pane gone"} {
		if !strings.Contains(view, text) {
			t.Fatalf("hiding guidance also hid %q: %q", text, view)
		}
	}
	for _, hint := range []string{"Enter delete", "Esc back"} {
		if strings.Contains(view, hint) {
			t.Fatalf("confirmation guidance %q remains visible when disabled", hint)
		}
	}
}

func TestHintsOffHidesOnlyLoadErrorGuidance(t *testing.T) {
	m := Model{width: 80, height: 20, theme: viewTheme{hintsOff: true}, err: errors.New("tmux unavailable")}
	view := m.View().Content
	if !strings.Contains(view, "tmux unavailable") {
		t.Fatalf("load error is hidden: %q", view)
	}
	if strings.Contains(view, "esc/q to close") {
		t.Fatalf("error view shows disabled guidance: %q", view)
	}
}

func TestViewHintsFitNarrowTerminals(t *testing.T) {
	m := Model{width: 42, height: 24, sessions: []tmux.Session{{Name: "session", Windows: []tmux.Window{{Name: "window"}}}}}
	for i, line := range strings.Split(m.View().Content, "\n") {
		if width := lipgloss.Width(line); width > 40 {
			t.Fatalf("line %d is %d columns wide in a 40-column view: %q", i, width, line)
		}
	}
}

func TestNewLoadsThemeOptionsFromEnvironment(t *testing.T) {
	t.Setenv("EZMUX_HINTS", "off")
	t.Setenv("EZMUX_BACKGROUND", "#111111")
	t.Setenv("EZMUX_ACCENT", "#222222")
	t.Setenv("EZMUX_SELECTION_BG", "#333333")
	t.Setenv("EZMUX_SELECTION_FG", "#444444")
	theme := New().viewTheme()
	if !theme.hintsOff || theme.background != "#111111" || theme.accent != "#222222" || theme.selectionBG != "#333333" || theme.selectionFG != "#444444" {
		t.Fatalf("theme options not loaded: %+v", theme)
	}
}

func TestVisibleWindowRangeCentersAndScrolls(t *testing.T) {
	start, end := visibleWindowRange(10, 5, 4)
	if start != 3 || end != 7 {
		t.Fatalf("visible range = [%d,%d), want [3,7)", start, end)
	}
	start, end = visibleWindowRange(10, 9, 4)
	if start != 6 || end != 10 {
		t.Fatalf("visible range at end = [%d,%d), want [6,10)", start, end)
	}
}
