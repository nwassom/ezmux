package ui

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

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

func TestWindowListDoesNotMoveWhenSessionWindowCountChanges(t *testing.T) {
	single := Model{
		width: 80, height: 24,
		sessions: []tmux.Session{{Name: "one", Windows: []tmux.Window{{Name: "only window"}}}},
	}
	many := Model{
		width: 80, height: 24,
		sessions: []tmux.Session{{Name: "many", Windows: []tmux.Window{
			{Name: "first window"}, {Name: "second"}, {Name: "third"}, {Name: "fourth"}, {Name: "fifth"}, {Name: "sixth window"},
		}}},
	}
	firstWindowRow := func(m Model, needle string) int {
		for row, line := range strings.Split(m.View().Content, "\n") {
			if strings.Contains(line, needle) {
				return row
			}
		}
		return -1
	}
	if singleRow, manyRow := firstWindowRow(single, "only window"), firstWindowRow(many, "first window"); singleRow != manyRow {
		t.Fatalf("first window moved between sessions: row %d vs %d", singleRow, manyRow)
	}
	panelTop := func(m Model) int {
		for row, line := range strings.Split(m.View().Content, "\n") {
			if strings.Contains(line, "╭") {
				return row
			}
		}
		return -1
	}
	initialPanelTop := panelTop(many)
	many.windowCursor = 5
	if nextPanelTop := panelTop(many); initialPanelTop != nextPanelTop {
		t.Fatalf("preview panel moved while scrolling: row %d -> %d", initialPanelTop, nextPanelTop)
	}
}

func TestPreviewExpandsIntoUnusedWindowRowsAndTracksTerminalHeight(t *testing.T) {
	models := []Model{
		{
			width: 100, height: 50, originWindowID: "@host",
			sessions: []tmux.Session{{Name: "host", Windows: []tmux.Window{{ID: "@host", Name: "shell"}}}},
		},
		{
			width: 100, height: 50, sessionCursor: 1,
			sessions: []tmux.Session{
				{Name: "short", Windows: []tmux.Window{{ID: "@1", Name: "one"}}},
				{Name: "many", Windows: []tmux.Window{{ID: "@2", Name: "two"}, {ID: "@3", Name: "three"}, {ID: "@4", Name: "four"}, {ID: "@5", Name: "five"}, {ID: "@6", Name: "six"}, {ID: "@7", Name: "seven"}}},
			},
			preview: []tmux.PanePreview{
				{Pane: tmux.Pane{Index: 0, Command: "bash", Active: true, Width: 80, Height: 40}, Content: "short preview"},
				{Pane: tmux.Pane{Index: 1, Command: "vim", Left: 80, Width: 40, Height: 20}, Content: "longer preview\nwith more lines"},
			},
		},
	}
	panelBounds := func(m Model) (int, int, []string) {
		lines := strings.Split(m.View().Content, "\n")
		top, bottom := -1, -1
		for row, line := range lines {
			if strings.Contains(line, "╭") {
				top = row
			}
			if strings.Contains(line, "╰") {
				bottom = row
			}
		}
		return top, bottom, lines
	}
	firstTop, firstBottom, firstLines := panelBounds(models[0])
	secondTop, secondBottom, secondLines := panelBounds(models[1])
	if models[0].layout(100, 50).windowRows != 1 || models[1].layout(100, 50).windowRows != 6 {
		t.Fatalf("window list did not use its actual row count: host=%d many=%d", models[0].layout(100, 50).windowRows, models[1].layout(100, 50).windowRows)
	}
	if firstTop >= secondTop || firstBottom != secondBottom || firstBottom-firstTop <= secondBottom-secondTop {
		t.Fatalf("preview did not absorb unused list rows while keeping its bottom fixed: host=[%d,%d], other=[%d,%d]", firstTop, firstBottom, secondTop, secondBottom)
	}
	if !strings.Contains(firstLines[0], "host") || !strings.Contains(secondLines[0], "many") ||
		!strings.Contains(firstLines[1], "WINDOWS") || !strings.Contains(secondLines[1], "WINDOWS") ||
		!strings.Contains(firstLines[2], "shell") || !strings.Contains(secondLines[2], "two") {
		t.Fatalf("session header/window list shifted: first=%q second=%q", firstLines[:3], secondLines[:3])
	}
	for _, lines := range [][]string{firstLines, secondLines} {
		if len(lines) != 50 || !strings.Contains(lines[len(lines)-3], "NAVIGATE") {
			t.Fatalf("view did not keep controls pinned to the bottom: lines=%d footer=%q", len(lines), lines[len(lines)-3:])
		}
	}
	short := models[0]
	short.height = 24
	if short.layout(100, 24).previewRows >= models[0].layout(100, 50).previewRows {
		t.Fatalf("preview did not adapt to terminal height: short=%d tall=%d", short.layout(100, 24).previewRows, models[0].layout(100, 50).previewRows)
	}
}

func TestViewStaysWithinTerminalDimensions(t *testing.T) {
	for _, size := range []struct{ width, height int }{{1, 1}, {12, 5}, {20, 8}, {80, 24}, {160, 60}} {
		m := Model{
			width: size.width, height: size.height,
			sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Name: "shell"}}}},
			preview: []tmux.PanePreview{{
				Pane:    tmux.Pane{Width: 120, Height: 80},
				Content: strings.Repeat("output line\n", 100) + "wide 界🙂 and combining e\u0301",
			}},
		}
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != size.height {
			t.Fatalf("%dx%d terminal produced %d rows", size.width, size.height, len(lines))
		}
		for row, line := range lines {
			if width := ansi.StringWidth(line); width > size.width {
				t.Fatalf("%dx%d terminal produced row %d with %d cells: %q", size.width, size.height, row, width, line)
			}
		}
	}
}

func TestResizeRebudgetsViewToNewDimensions(t *testing.T) {
	m := Model{width: 100, height: 50, sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Name: "shell"}}}}}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 17, Height: 7})
	lines := strings.Split(updated.(Model).View().Content, "\n")
	if len(lines) != 7 {
		t.Fatalf("resized view has %d rows, want 7", len(lines))
	}
	for row, line := range lines {
		if width := ansi.StringWidth(line); width > 17 {
			t.Fatalf("resized row %d is %d cells wide, want at most 17: %q", row, width, line)
		}
	}
}

func TestPreviewControlsCannotEscapeOrResetPopupStyling(t *testing.T) {
	m := Model{
		width: 80, height: 24,
		theme:    viewTheme{background: "#112233"},
		sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{ID: "@preview", Name: "shell"}}}},
		preview: []tmux.PanePreview{{
			Pane: tmux.Pane{Width: 80, Height: 20},
			Content: "\x1b[31mRED\x1b[0mnormal " +
				"\x1b[48;2;1;2;3mCOLOR\x1b[49mbase \x1b[38;2;0;0;0mBLACK " +
				"\x1b[2Jerase\x1b[?25lhide\x1b]52;c;secret\aosc\x1bPdata\x1b\\tail" +
				"\x9b2JC1erase\x90dcs\x9c",
		}},
	}
	view := m.View().Content
	assertOnlySGR(t, view)
	for _, forbidden := range []string{"\x1b[2J", "\x1b[?25l", "\x1b]52;", "\x1bP", "\x07", "\x9b2J", "\x90dcs"} {
		if strings.Contains(view, forbidden) {
			t.Fatalf("preview control sequence %q reached the popup output", forbidden)
		}
	}
	for _, supported := range []string{"\x1b[31mRED", "\x1b[48;2;1;2;3mCOLOR", "\x1b[38;2;0;0;0mBLACK"} {
		if !strings.Contains(view, supported) {
			t.Fatalf("supported preview styling %q was discarded", supported)
		}
	}
	baseBackground := backgroundPrefix(lipgloss.Color("#112233"))
	if !strings.Contains(view, "\x1b[0m"+baseBackground+"normal") || !strings.Contains(view, "COLOR"+baseBackground+"base") {
		t.Fatalf("preview reset did not restore the configured popup background: %q", view)
	}
	if strings.Contains(view, "\x1b[0mnormal") || strings.Contains(view, "\x1b[49mbase") {
		t.Fatal("preview reset escaped the popup background instead of restoring the configured background")
	}
}

func assertOnlySGR(t *testing.T, value string) {
	t.Helper()
	sgr := regexp.MustCompile(`\x1b\[[0-9;:]*m`)
	plain := sgr.ReplaceAllString(value, "")
	if strings.ContainsRune(plain, '\x1b') || !utf8.ValidString(plain) {
		t.Fatalf("view contains a non-SGR escape or invalid UTF-8: %q", plain)
	}
	for _, r := range plain {
		if unicode.IsControl(r) && r != '\n' {
			t.Fatalf("view contains a terminal control character U+%04X", r)
		}
	}
}

func TestSelectedWindowHighlightCoversActiveLabelAndPadding(t *testing.T) {
	m := Model{
		width: 80, height: 24,
		sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Name: "shell", Active: true}}}},
	}
	line := strings.Split(m.View().Content, "\n")[2]
	active := strings.Index(line, "ACTIVE")
	if active < 0 {
		t.Fatalf("active marker missing from selected row: %q", line)
	}
	reset := strings.Index(line[active+len("ACTIVE"):], "\x1b[0m")
	if reset < 0 {
		t.Fatalf("selected style has no row-ending reset: %q", line)
	}
	if padding := ansi.StringWidth(line[active+len("ACTIVE") : active+len("ACTIVE")+reset]); padding == 0 {
		t.Fatalf("selected background ends at the ACTIVE label instead of covering row padding: %q", line)
	}
}

func TestPreviewContentDoesNotMoveUISections(t *testing.T) {
	contents := []string{
		"",
		strings.Repeat("substantial command output\n", 80),
		strings.Repeat("a", 500),
		"\x1b[32mcolored output\x1b[0m",
		"wide 界面 🙂 and combining e\u0301",
		"\x1b[?1049hfull-screen TUI\x1b[?1049l",
	}
	var wantHeader, wantFirstWindow, wantPanel, wantFooter int
	for i, content := range contents {
		m := Model{
			width: 100, height: 50,
			sessions: []tmux.Session{{Name: "work", Windows: []tmux.Window{{Name: "shell"}}}},
			preview: []tmux.PanePreview{{
				Pane: tmux.Pane{Width: 100, Height: 80}, Content: content,
			}},
		}
		lines := strings.Split(m.View().Content, "\n")
		header, firstWindow, panel, footer := -1, -1, -1, -1
		for row, line := range lines {
			switch {
			case header == -1 && strings.Contains(line, "WINDOWS"):
				header = row
			case firstWindow == -1 && strings.Contains(line, "shell"):
				firstWindow = row
			case panel == -1 && strings.Contains(line, "╭"):
				panel = row
			case footer == -1 && strings.Contains(line, "NAVIGATE"):
				footer = row
			}
		}
		if i == 0 {
			wantHeader, wantFirstWindow, wantPanel, wantFooter = header, firstWindow, panel, footer
		} else if header != wantHeader || firstWindow != wantFirstWindow || panel != wantPanel || footer != wantFooter {
			t.Fatalf("preview %d moved UI sections: header/window/panel/footer=[%d %d %d %d], want [%d %d %d %d]",
				i, header, firstWindow, panel, footer, wantHeader, wantFirstWindow, wantPanel, wantFooter)
		}
	}
}

func TestViewShowsSelectedWindowAndItsPreview(t *testing.T) {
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
	if !strings.Contains(lines[0], "work") || !strings.Contains(lines[1], "WINDOWS") || !strings.Contains(view.Content, "PREVIEW — shell") {
		t.Fatalf("session/window headings are missing: %q", lines)
	}
	if strings.Contains(lines[0], "1  work") {
		t.Fatalf("session tab includes a confusing ordinal: %q", lines[0])
	}
	if !strings.Contains(lines[2], "shell") || !strings.Contains(view.Content, "PREVIEW — shell") || !strings.Contains(view.Content, "Pane 0 · bash") || !strings.Contains(view.Content, "Pane 1 · vim") || !strings.Contains(view.Content, "current terminal output") || !strings.Contains(view.Content, "second pane output") {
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
	selectedLine, otherLine := ansi.Strip(lines[2]), ansi.Strip(lines[3])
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
	view := m.View().Content
	if !strings.Contains(view, "RENAME WINDOW") || !strings.Contains(view, "New Name: new name") || !strings.Contains(view, "Enter save") {
		t.Fatalf("rename prompt is not visible in the preview panel: %q", view)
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
		if width := lipgloss.Width(line); width > 42 {
			t.Fatalf("line %d is %d columns wide in a 42-column view: %q", i, width, line)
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

func TestVisibleWindowRangeKeepsCursorVisibleAndScrollsAtEdges(t *testing.T) {
	start, end := visibleWindowRange(10, 5, 4)
	if start != 2 || end != 6 {
		t.Fatalf("visible range = [%d,%d), want [2,6)", start, end)
	}
	start, end = visibleWindowRange(10, 9, 4)
	if start != 6 || end != 10 {
		t.Fatalf("visible range at end = [%d,%d), want [6,10)", start, end)
	}
}
