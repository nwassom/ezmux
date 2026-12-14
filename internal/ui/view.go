package ui

import (
	"fmt"
	"image/color"
	"os"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nwassom/ezmux/internal/tmux"
)

var (
	dim   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	muted = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
)

type viewTheme struct {
	background  string
	accent      string
	selectionBG string
	selectionFG string
	hintsOff    bool
}

type viewStyles struct {
	accent, selected, panelBorder, keycap, label, active, error lipgloss.Style
}

func loadViewTheme() viewTheme {
	return viewTheme{
		background:  envOr("EZMUX_BACKGROUND", "#1e1e2e"),
		accent:      envOr("EZMUX_ACCENT", "#89dceb"),
		selectionBG: envOr("EZMUX_SELECTION_BG", "#313244"),
		selectionFG: envOr("EZMUX_SELECTION_FG", "#cdd6f4"),
		hintsOff:    strings.EqualFold(os.Getenv("EZMUX_HINTS"), "off"),
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func (m Model) viewTheme() viewTheme {
	defaults := viewTheme{background: "#1e1e2e", accent: "#89dceb", selectionBG: "#313244", selectionFG: "#cdd6f4"}
	if m.theme.background == "" {
		m.theme.background = defaults.background
	}
	if m.theme.accent == "" {
		m.theme.accent = defaults.accent
	}
	if m.theme.selectionBG == "" {
		m.theme.selectionBG = defaults.selectionBG
	}
	if m.theme.selectionFG == "" {
		m.theme.selectionFG = defaults.selectionFG
	}
	return m.theme
}

func (t viewTheme) styles() viewStyles {
	return viewStyles{
		accent:      lipgloss.NewStyle().Foreground(lipgloss.Color(t.accent)).Bold(true),
		selected:    lipgloss.NewStyle().Background(lipgloss.Color(t.selectionBG)).Foreground(lipgloss.Color(t.selectionFG)).Bold(true),
		panelBorder: lipgloss.NewStyle().Foreground(lipgloss.Color("60")),
		keycap:      lipgloss.NewStyle().Background(lipgloss.Color(t.accent)).Foreground(lipgloss.Color(t.background)).Bold(true).Padding(0, 1),
		label:       lipgloss.NewStyle().Foreground(lipgloss.Color(t.selectionFG)),
		active:      lipgloss.NewStyle().Foreground(lipgloss.Color(t.accent)).Bold(true),
		error:       lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true),
	}
}

func (m Model) View() tea.View {
	theme := m.viewTheme()
	styles := theme.styles()
	width := max(32, m.width-2)
	height := max(8, m.height)
	background := lipgloss.Color(theme.background)
	if m.err != nil && len(m.sessions) == 0 {
		lines := []string{"ezmux", "", m.err.Error()}
		if !theme.hintsOff {
			lines = append(lines, "", muted.Render("esc/q to close"))
		}
		content := strings.Join(lines, "\n")
		view := tea.NewView(fillBackground(content, width, background))
		view.BackgroundColor = background
		return view
	}

	start, end, windowOffset, windowRows := m.windowViewport()
	footerRows := 0
	if m.resizeErr != "" {
		footerRows++
	}
	activeMode := m.moveMode || m.moveAnimating || m.deleteTarget != deleteNone || m.deleteMode || m.renameTarget != renameNone || m.createMode
	if activeMode {
		footerRows++
	} else if !theme.hintsOff {
		footerRows += 3
	}
	previewRows := max(1, height-windowRows-5-footerRows)
	windows := m.displayWindows()

	heading := fmt.Sprintf("WINDOWS — %s (%d)", m.selectedSessionName(), len(windows))
	if m.moveMode {
		heading = "MOVE · " + m.movingWindowName()
	} else if m.moveAnimating {
		heading = fmt.Sprintf("MOVING %s…", m.movingWindowName())
	} else if m.moveErr != "" {
		heading = "MOVE FAILED — " + m.moveErr
	}
	if start > 0 {
		heading += " ↑"
	}
	if end < len(windows) {
		heading += " ↓"
	}
	lines := []string{
		center(ansi.Truncate(m.sessionTabs(width, styles), width, "…"), width),
		center(styles.accent.Render(clip(heading, width)), width),
	}
	windowWidth := min(60, width)
	for row := 0; row < windowRows; row++ {
		windowLine := ""
		index := start + row - windowOffset
		if index >= start && index < end {
			window := windows[index]
			cursor := m.windowCursor
			if m.moveMode {
				cursor = m.moveFrom
			} else if m.moveAnimating {
				cursor = m.moveFrame
			}
			windowMarker := marker(index == cursor)
			if (m.moveMode || m.moveAnimating) && index == cursor {
				windowMarker = "↕"
			} else if m.moveMode && index == m.moveTo {
				if m.moveFrom < m.moveTo {
					windowMarker = "↓"
				} else if m.moveFrom > m.moveTo {
					windowMarker = "↑"
				}
			}
			windowLine = fmt.Sprintf("%s %-3d  %s", windowMarker, window.Index, window.Name)
			if window.Active {
				windowLine += styles.active.Render("  ACTIVE")
			}
			windowLine = ansi.Truncate(windowLine, windowWidth, "…")
			windowLine += strings.Repeat(" ", max(0, windowWidth-lipgloss.Width(windowLine)))
			if index == cursor {
				windowLine = styles.selected.Render(windowLine)
			}
		} else if len(windows) == 0 && row == windowRows/2 {
			windowLine = muted.Render("No windows in this session.")
		}
		lines = append(lines, center(windowLine, width))
	}
	lines = append(lines, center(styles.accent.Render(m.previewTitle()), width))
	panelWidth := max(20, width-8)
	innerWidth := panelWidth - 4
	lines = append(lines, center(styles.panelBorder.Render("╭"+strings.Repeat("─", panelWidth-2)+"╮"), width))
	previewLines := renderPaneLayout(m.preview, m.previewErr, previewRows, innerWidth, styles)
	if m.createMode {
		previewLines = renderChoiceMenu([][2]string{{"w", "New window in " + m.selectedSessionName()}, {"s", "New session"}}, previewRows, innerWidth, styles)
	} else if m.deleteMode {
		previewLines = renderChoiceMenu([][2]string{{"s", "Delete session"}, {"w", "Remove window"}}, previewRows, innerWidth, styles)
	} else if m.deleteTarget != deleteNone {
		previewLines = renderDeleteConfirm(m.deleteTarget, m.deleteName, m.deleteLastWindow, m.deleteErr, previewRows, innerWidth, styles)
	} else if m.renameTarget != renameNone {
		previewLines = renderRenameEditor(m.renameValue, m.renameErr, previewRows, innerWidth, styles)
	}
	for _, line := range previewLines {
		lines = append(lines, center(frameLine(line, panelWidth, styles), width))
	}
	lines = append(lines, center(styles.panelBorder.Render("╰"+strings.Repeat("─", panelWidth-2)+"╯"), width))
	if m.resizeErr != "" {
		lines = append(lines, center(styles.error.Render(clip("Resize failed: "+m.resizeErr, width)), width))
	}
	if m.moveMode {
		if !theme.hintsOff {
			instruction := "j/k destination · Enter place · Esc back"
			if m.mouseDown {
				instruction = "Release to place · Esc back"
			}
			lines = append(lines, center(muted.Render(instruction), width))
		}
	} else if m.moveAnimating {
		lines = append(lines, center(muted.Render("Moving window…"), width))
	} else if m.deleteTarget != deleteNone {
		if m.deleteBusy {
			lines = append(lines, center(muted.Render("Deleting…"), width))
		} else if !theme.hintsOff {
			action := "Enter delete · Esc back"
			if m.deleteLastWindow {
				action = "Enter also ends session · Esc back"
			}
			lines = append(lines, center(muted.Render(action), width))
		}
	} else if m.renameTarget != renameNone {
		if !theme.hintsOff {
			action := "Enter save · Esc back"
			if m.renameTarget == createSession || m.renameTarget == createWindow {
				action = "Type a name · Enter create · Esc back"
			}
			lines = append(lines, center(muted.Render(action), width))
		}
	} else if (m.createMode || m.deleteMode) && !theme.hintsOff {
		lines = append(lines, center(muted.Render("Choose an option · Esc back"), width))
	} else if !theme.hintsOff {
		lines = append(lines,
			center(ansi.Truncate(renderKeyGroup("NAVIGATE", [][2]string{{"←/→", "Sessions"}, {"↑/↓", "Windows"}, {"Enter", "Switch"}}, styles), width, "…"), width),
			center(ansi.Truncate(renderKeyGroup("ACTIONS", [][2]string{{"c", "Create"}, {"d", "Delete"}, {"m", "Move"}}, styles), width, "…"), width),
			center(ansi.Truncate(renderKeyGroup("RENAME", [][2]string{{"s", "Session"}, {"w", "Window"}}, styles), width, "…"), width),
		)
	}

	view := tea.NewView(fillBackground(strings.Join(lines, "\n"), width, background))
	view.BackgroundColor = background
	view.MouseMode = tea.MouseModeAllMotion
	return view
}

func (m Model) sessionTabs(width int, styles viewStyles) string {
	if len(m.sessions) == 0 {
		return muted.Render("no tmux sessions")
	}
	labels := make([]string, 0, len(m.sessions))
	for i, label := range m.sessionLabels(width) {
		if i == m.sessionCursor {
			labels = append(labels, styles.selected.Render(label))
		} else {
			labels = append(labels, muted.Render(label))
		}
	}
	return strings.Join(labels, "  ")
}

func (m Model) sessionLabels(width int) []string {
	labels := make([]string, len(m.sessions))
	for i, session := range m.sessions {
		labels[i] = fmt.Sprintf(" %s ", clip(session.Name, max(8, width/len(m.sessions)-2)))
	}
	return labels
}

func (m Model) sessionAt(x int) int {
	width := max(32, m.width-2)
	labels := m.sessionLabels(width)
	totalWidth := max(0, len(labels)-1) * 2
	for _, label := range labels {
		totalWidth += lipgloss.Width(label)
	}
	left := max(0, (width-totalWidth)/2)
	if totalWidth > width {
		left = 0
	}
	for i, label := range labels {
		right := left + lipgloss.Width(label)
		if x >= left && x < right && x < width {
			return i
		}
		left = right + 2
	}
	return -1
}

func (m Model) windowAt(y int) int {
	start, end, offset, rows := m.windowViewport()
	row := y - 2
	if row < 0 || row >= rows {
		return -1
	}
	index := start + row - offset
	if index < start || index >= end {
		return -1
	}
	return index
}

func (m Model) windowViewport() (start, end, offset, rows int) {
	rows = min(10, max(1, (max(8, m.height)-8)/3))
	windows := m.displayWindows()
	cursor := m.windowCursor
	if m.moveMode {
		cursor = m.moveTo
	} else if m.moveAnimating {
		cursor = m.moveFrame
	}
	start, end = visibleWindowRange(len(windows), cursor, rows)
	if m.windowScrollFrozen {
		start = min(max(0, m.windowScrollStart), max(0, len(windows)-rows))
		end = min(len(windows), start+rows)
	}
	offset = max(0, (rows-(end-start))/2)
	return
}

func (m Model) displayWindows() []tmux.Window {
	if !m.moveAnimating {
		return m.windows()
	}
	return reorderWindows(m.moveWindows, m.moveFrom, m.moveFrame)
}

func (m Model) movingWindowName() string {
	if m.moveFrom >= 0 && m.moveFrom < len(m.moveWindows) {
		return m.moveWindows[m.moveFrom].Name
	}
	return "window"
}

func reorderWindows(windows []tmux.Window, from, to int) []tmux.Window {
	if from < 0 || from >= len(windows) || to < 0 || to >= len(windows) {
		return windows
	}
	result := append([]tmux.Window(nil), windows...)
	window := result[from]
	if from < to {
		copy(result[from:to], result[from+1:to+1])
	} else if from > to {
		copy(result[to+1:from+1], result[to:from])
	}
	result[to] = window
	return result
}

func (m Model) previewTitle() string {
	if m.createMode {
		return "CREATE"
	}
	if m.deleteMode {
		return "DELETE"
	}
	if m.deleteTarget == deleteWindow {
		return "DELETE WINDOW"
	}
	if m.deleteTarget == deleteSession {
		return "DELETE SESSION"
	}
	if m.renameTarget == createWindow {
		return "CREATE WINDOW"
	}
	if m.renameTarget == createSession {
		return "CREATE SESSION"
	}
	if m.renameTarget == renameWindow {
		return "RENAME WINDOW"
	}
	if m.renameTarget == renameSession {
		return "RENAME SESSION"
	}
	_, window, ok := m.selection()
	if !ok {
		return "PREVIEW"
	}
	return "PREVIEW — " + window.Name
}

func renderChoiceMenu(choices [][2]string, height, width int, styles viewStyles) []string {
	lines := make([]string, height)
	start := max(0, (height-len(choices)*2)/2)
	for i, choice := range choices {
		row := start + i*2
		if row >= height {
			break
		}
		key := styles.keycap.Render(choice[0])
		label := styles.label.Render(clip(choice[1], max(0, width-lipgloss.Width(key)-1)))
		lines[row] = center(key+" "+label, width)
	}
	return lines
}

func renderKeyGroup(title string, hints [][2]string, styles viewStyles) string {
	parts := []string{muted.Render(title)}
	for _, hint := range hints {
		parts = append(parts, styles.keycap.Render(hint[0])+" "+styles.label.Render(hint[1]))
	}
	return strings.Join(parts, "   ")
}

func renderRenameEditor(value, err string, height, width int, styles viewStyles) []string {
	lines := make([]string, height)
	if height == 0 {
		return lines
	}
	row := height / 2
	lines[row] = center(styles.accent.Render(clip("New Name: "+value+"▏", width)), width)
	if err != "" && row+1 < height {
		lines[row+1] = center(muted.Render(clip(err, width)), width)
	}
	return lines
}

func renderDeleteConfirm(target deleteTarget, name string, lastWindow bool, err string, height, width int, styles viewStyles) []string {
	lines := make([]string, height)
	if height == 0 {
		return lines
	}
	row := height / 2
	item := "window"
	if target == deleteSession {
		item = "session"
	}
	lines[row] = center(styles.accent.Render(clip(fmt.Sprintf("Delete %s %q?", item, name), width)), width)
	warning := ""
	if target == deleteSession {
		warning = "This closes all windows in the session."
	} else if lastWindow {
		warning = "This is its last window; confirming also ends the session."
	}
	if warning != "" && row+1 < height {
		lines[row+1] = center(muted.Render(clip(warning, width)), width)
	}
	if err != "" {
		errRow := row + 1
		if warning != "" {
			errRow++
		}
		if errRow < height {
			lines[errRow] = center(muted.Render(clip(err, width)), width)
		}
	}
	return lines
}

func (m Model) selectedSessionName() string {
	if m.sessionCursor < 0 || m.sessionCursor >= len(m.sessions) {
		return ""
	}
	return m.sessions[m.sessionCursor].Name
}

func renderPaneLayout(panes []tmux.PanePreview, captureErr error, height, width int, styles viewStyles) []string {
	if captureErr != nil {
		return fillLines(muted.Render("Preview unavailable: "+captureErr.Error()), height)
	}
	if len(panes) == 0 {
		return fillLines(muted.Render("Select a window to preview its panes."), height)
	}

	totalWidth, totalHeight := 0, 0
	for _, pane := range panes {
		totalWidth = max(totalWidth, pane.Pane.Left+pane.Pane.Width)
		totalHeight = max(totalHeight, pane.Pane.Top+pane.Pane.Height)
	}
	if totalWidth == 0 || totalHeight == 0 {
		return fillLines(clipAnsi(panes[0].Content, width), height)
	}

	visuals := make([]paneVisual, 0, len(panes))
	for _, preview := range panes {
		bounds := scalePane(preview.Pane, totalWidth, totalHeight, width, height)
		content := strings.Split(strings.TrimRight(preview.Content, "\n"), "\n")
		if len(content) == 1 && content[0] == "" {
			content = nil
		}
		if preview.Pane.Height > 0 && len(content) > preview.Pane.Height {
			content = content[len(content)-preview.Pane.Height:]
		}
		visuals = append(visuals, paneVisual{preview: preview, bounds: bounds, content: content})
	}
	sort.Slice(visuals, func(i, j int) bool { return visuals[i].bounds.left < visuals[j].bounds.left })

	rows := make([]string, height)
	for y := 0; y < height; y++ {
		var row strings.Builder
		cursor, priorRight := 0, -1
		for _, visual := range visuals {
			if y < visual.bounds.top || y >= visual.bounds.bottom {
				continue
			}
			left := visual.bounds.left
			if priorRight >= 0 && visual.preview.Pane.Left >= priorRight && cursor < width {
				row.WriteString(styles.panelBorder.Render("│"))
				cursor++
			}
			if left < cursor {
				left = cursor
			}
			if left > cursor {
				row.WriteString(strings.Repeat(" ", left-cursor))
				cursor = left
			}
			right := min(width, visual.bounds.right)
			cellWidth := max(0, right-cursor)
			if cellWidth == 0 {
				continue
			}
			localY := y - visual.bounds.top
			var text string
			if localY == 0 {
				label := fmt.Sprintf("Pane %d · %s", visual.preview.Pane.Index, visual.preview.Pane.Command)
				if visual.preview.Pane.Active {
					text = styles.accent.Render(clip(label, cellWidth))
				} else {
					text = dim.Render(clip(label, cellWidth))
				}
			} else if line := localY - 1; line < len(visual.content) {
				text = clipAnsi(visual.content[line], cellWidth)
			}
			row.WriteString(text)
			cursor += lipgloss.Width(text)
			if padding := cellWidth - lipgloss.Width(text); padding > 0 {
				row.WriteString(strings.Repeat(" ", padding))
				cursor += padding
			}
			priorRight = visual.preview.Pane.Left + visual.preview.Pane.Width
		}
		if cursor < width {
			row.WriteString(strings.Repeat(" ", width-cursor))
		}
		rows[y] = row.String()
	}
	return rows
}

type paneVisual struct {
	preview tmux.PanePreview
	bounds  paneBounds
	content []string
}

type paneBounds struct{ left, top, right, bottom int }

func scalePane(pane tmux.Pane, totalWidth, totalHeight, width, height int) paneBounds {
	return paneBounds{
		left:   pane.Left * width / totalWidth,
		top:    pane.Top * height / totalHeight,
		right:  (pane.Left + pane.Width) * width / totalWidth,
		bottom: (pane.Top + pane.Height) * height / totalHeight,
	}
}

func fillLines(first string, height int) []string {
	lines := make([]string, height)
	if height > 0 {
		lines[0] = first
	}
	return lines
}

func frameLine(content string, width int, styles viewStyles) string {
	content = ansi.Truncate(content, width-4, "…")
	line := styles.panelBorder.Render("│") + "  " + content
	line += strings.Repeat(" ", max(0, width-1-lipgloss.Width(line))) + styles.panelBorder.Render("│")
	return line
}

func visibleWindowRange(total, cursor, visible int) (int, int) {
	if total <= visible {
		return 0, total
	}
	start := max(0, min(cursor-visible/2, total-visible))
	return start, start + visible
}

func center(value string, width int) string {
	padding := max(0, (width-lipgloss.Width(value))/2)
	return strings.Repeat(" ", padding) + value
}

func fillBackground(content string, width int, background color.Color) string {
	style := lipgloss.NewStyle().Background(background).Width(width)
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = style.Render(ansi.Truncate(line, width, "…"))
	}
	return strings.Join(lines, "\n")
}

func clip(value string, width int) string {
	return ansi.Truncate(value, width, "…")
}

func clipAnsi(value string, width int) string {
	return ansi.Truncate(value, width, "…")
}

func marker(isSelected bool) string {
	if isSelected {
		return "›"
	}
	return " "
}
