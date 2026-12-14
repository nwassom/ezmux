package tmux

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// tmux escapes control characters in format output, so this separator arrives as the text "\037".
const fieldSeparator = "\\037"

type Session struct {
	ID, Name string
	Windows  []Window
}
type Window struct {
	ID, SessionID string
	Index         int
	Name          string
	Active        bool
	ActivePaneID  string
	Panes         []Pane
}
type Pane struct {
	ID, WindowID, Command string
	Index, Width, Height  int
	Left, Top             int
	Active                bool
}
type PanePreview struct {
	Pane    Pane
	Content string
}
type Client struct{}

func (Client) ResizeFloatingPane(width, height string) error {
	if os.Getenv("EZMUX_FLOATING") != "1" {
		return nil
	}
	paneID := os.Getenv("TMUX_PANE")
	if paneID == "" {
		return nil
	}
	out, err := run("display-message", "-p", "-t", paneID, "#{pane_width} #{pane_height} #{pane_left} #{pane_top} #{window_width} #{window_height}")
	if err != nil {
		return err
	}
	var paneWidth, paneHeight, paneLeft, paneTop, windowWidth, windowHeight int
	if _, err := fmt.Sscanf(out, "%d %d %d %d %d %d", &paneWidth, &paneHeight, &paneLeft, &paneTop, &windowWidth, &windowHeight); err != nil {
		return fmt.Errorf("unexpected floating pane dimensions: %q", out)
	}
	widthCells, heightCells := sizeInCells(width, windowWidth), sizeInCells(height, windowHeight)
	left, top := (windowWidth-widthCells)/2, (windowHeight-heightCells)/2
	if paneWidth == widthCells && paneHeight == heightCells && paneLeft == left && paneTop == top {
		return nil
	}
	_, err = run("resize-pane", "-t", paneID, "-x", width, "-y", height, ";", "move-pane", "-s", paneID, "-P", "centre")
	return err
}

func (Client) Sessions() ([]Session, error) {
	out, err := run("list-sessions", "-F", "#{session_id}"+fieldSeparator+"#{session_name}")
	if err != nil {
		return nil, err
	}
	result := ParseSessions(out)
	out, err = run("list-windows", "-a", "-F", strings.Join([]string{"#{window_id}", "#{session_id}", "#{window_index}", "#{window_name}", "#{window_active}", "#{pane_id}"}, fieldSeparator))
	if err != nil {
		return nil, err
	}
	sessionsByID := make(map[string]int, len(result))
	for i := range result {
		sessionsByID[result[i].ID] = i
	}
	for _, window := range ParseWindows(out) {
		if i, ok := sessionsByID[window.SessionID]; ok {
			result[i].Windows = append(result[i].Windows, window)
		}
	}
	allPanes, err := panes()
	if err != nil {
		return nil, err
	}
	panesByWindow := make(map[string][]Pane)
	for _, pane := range allPanes {
		panesByWindow[pane.WindowID] = append(panesByWindow[pane.WindowID], pane)
	}
	for i := range result {
		for j := range result[i].Windows {
			result[i].Windows[j].Panes = panesByWindow[result[i].Windows[j].ID]
		}
	}
	return result, nil
}

func (Client) CurrentSelection() (string, string, error) {
	paneID := os.Getenv("TMUX_PANE")
	if paneID == "" {
		return "", "", nil
	}
	out, err := run("display-message", "-p", "-t", paneID, "#{session_id} #{window_id}")
	if err != nil {
		return "", "", err
	}
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return "", "", fmt.Errorf("unexpected current selection: %q", out)
	}
	return fields[0], fields[1], nil
}

func ParseSessions(output string) []Session {
	var result []Session
	for _, line := range lines(output) {
		fields := strings.Split(line, fieldSeparator)
		if len(fields) != 2 {
			continue
		}
		result = append(result, Session{ID: fields[0], Name: fields[1]})
	}
	return result
}

func (Client) Capture(window Window) ([]PanePreview, error) {
	panes := window.Panes
	if len(panes) == 0 && window.ActivePaneID != "" {
		panes = []Pane{{ID: window.ActivePaneID, Active: true}}
	}
	previews := make([]PanePreview, 0, len(panes))
	for _, pane := range panes {
		content, err := run("capture-pane", "-p", "-e", "-S", "-100", "-t", pane.ID)
		if err != nil {
			return nil, err
		}
		previews = append(previews, PanePreview{Pane: pane, Content: content})
	}
	return previews, nil
}
func (Client) Switch(session Session, window Window) error {
	_, err := run("switch-client", "-t", session.ID+":"+window.ID)
	return err
}

func (Client) RenameWindow(windowID, name string) error {
	_, err := run("rename-window", "-t", windowID, name)
	return err
}

func (Client) RenameSession(sessionID, name string) error {
	_, err := run("rename-session", "-t", sessionID, name)
	return err
}

func (Client) NewSession(name string) (string, error) {
	out, err := run("new-session", "-d", "-P", "-F", "#{session_id}", "-s", name)
	return strings.TrimSpace(out), err
}

func (Client) NewWindow(sessionID, name string) (string, error) {
	out, err := run("new-window", "-d", "-P", "-F", "#{window_id}", "-t", sessionID, "-n", name)
	return strings.TrimSpace(out), err
}

func (Client) KillSession(sessionID string) error {
	_, err := run("kill-session", "-t", sessionID)
	return err
}

func (Client) UnlinkWindow(target string) error {
	_, err := run("unlink-window", "-k", "-t", target)
	return err
}

func (Client) MoveWindow(session Session, windows []Window, from, to int) error {
	if from < 0 || from >= len(windows) || to < 0 || to >= len(windows) {
		return fmt.Errorf("window move out of range: %d to %d", from, to)
	}
	for _, pair := range windowSwapSteps(windows, from, to) {
		_, err := run("swap-window", "-d", "-s", session.ID+":"+pair[0], "-t", session.ID+":"+pair[1])
		if err != nil {
			return err
		}
	}
	return nil
}

func windowSwapSteps(windows []Window, from, to int) [][2]string {
	if from < 0 || from >= len(windows) || to < 0 || to >= len(windows) || from == to {
		return nil
	}
	steps := make([][2]string, 0, len(windows)-1)
	step := 1
	if from > to {
		step = -1
	}
	for i := from + step; i != to+step; i += step {
		steps = append(steps, [2]string{windows[from].ID, windows[i].ID})
	}
	return steps
}

func sizeInCells(value string, total int) int {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "%") {
		percent, err := strconv.Atoi(strings.TrimSuffix(value, "%"))
		if err != nil {
			return 1
		}
		return max(1, total*percent/100-2)
	}
	size, err := strconv.Atoi(value)
	if err != nil {
		return 1
	}
	return max(1, size-2)
}

func panes() ([]Pane, error) {
	fields := []string{"#{window_id}", "#{pane_id}", "#{pane_index}", "#{pane_active}", "#{pane_width}", "#{pane_height}", "#{pane_left}", "#{pane_top}", "#{pane_current_command}"}
	format := strings.Join(fields, fieldSeparator)
	out, err := run("list-panes", "-a", "-F", format)
	if err != nil {
		return nil, err
	}
	return ParsePanes(out), nil
}

func ParsePanes(output string) []Pane {
	var result []Pane
	for _, line := range lines(output) {
		fields := strings.Split(line, fieldSeparator)
		if len(fields) != 9 {
			continue
		}
		values := [5]int{}
		valid := true
		for i, fieldIndex := range []int{2, 4, 5, 6, 7} {
			value, err := strconv.Atoi(fields[fieldIndex])
			if err != nil {
				valid = false
				break
			}
			values[i] = value
		}
		if !valid {
			continue
		}
		result = append(result, Pane{WindowID: fields[0], ID: fields[1], Index: values[0], Active: fields[3] == "1", Width: values[1], Height: values[2], Left: values[3], Top: values[4], Command: fields[8]})
	}
	return result
}

func ParseWindows(output string) []Window {
	var result []Window
	for _, line := range lines(output) {
		fields := strings.Split(line, fieldSeparator)
		if len(fields) != 6 {
			continue
		}
		index, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		result = append(result, Window{ID: fields[0], SessionID: fields[1], Index: index, Name: fields[3], Active: fields[4] == "1", ActivePaneID: fields[5]})
	}
	return result
}

func run(args ...string) (string, error) {
	cmd := exec.Command("tmux", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return "", fmt.Errorf("tmux: %s", message)
		}
		return "", err
	}
	return string(out), nil
}

func lines(output string) []string {
	output = strings.TrimRight(output, "\r\n")
	if output == "" {
		return nil
	}
	return strings.Split(output, "\n")
}
