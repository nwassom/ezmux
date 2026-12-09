package tmux

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResizeFloatingPaneTracksWindowResize(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}

	socket := filepath.Join(t.TempDir(), "tmux.sock")
	runTmux := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("tmux", append([]string{"-S", socket}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	runTmux("-f", "/dev/null", "new-session", "-d", "-x", "80", "-y", "24", "-s", "test")
	t.Cleanup(func() { _ = exec.Command("tmux", "-S", socket, "kill-server").Run() })
	paneID := runTmux("new-pane", "-d", "-O", "-B", "single", "-x", "85%", "-y", "80%", "-X", "7%", "-Y", "10%", "-t", "test:0", "-P", "-F", "#{pane_id}", "sleep 60")
	paneID = strings.TrimSpace(paneID)
	serverPID := strings.TrimSpace(runTmux("display-message", "-p", "#{pid}"))
	t.Setenv("TMUX", fmt.Sprintf("%s,%s,0", socket, serverPID))
	t.Setenv("TMUX_PANE", paneID)
	t.Setenv("EZMUX_FLOATING", "1")

	runTmux("resize-window", "-t", "test:0", "-x", "160", "-y", "50")
	if err := (Client{}).ResizeFloatingPane(); err != nil {
		t.Fatal(err)
	}
	var width, height, left, top int
	_, err := fmt.Sscanf(runTmux("display-message", "-t", paneID, "-p", "#{pane_width} #{pane_height} #{pane_left} #{pane_top}"), "%d %d %d %d", &width, &height, &left, &top)
	if err != nil {
		t.Fatal(err)
	}
	if width != 134 || height != 38 || left != 13 || top != 6 {
		t.Fatalf("floating pane geometry = %dx%d at %d,%d, want 134x38 at 13,6", width, height, left, top)
	}
}

func TestClientReadsSessionsAndWindowsFromTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	if err := exec.Command("tmux", "list-sessions").Run(); err != nil {
		t.Skip("no tmux server is running")
	}

	sessions, err := (Client{}).Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) == 0 {
		t.Fatal("tmux sessions were not parsed")
	}
	for _, session := range sessions {
		if len(session.Windows) == 0 || len(session.Windows[0].Panes) == 0 {
			t.Fatalf("session has no parsed windows or pane: %#v", session)
		}
	}
	previews, err := (Client{}).Capture(sessions[0].Windows[0])
	if err != nil || len(previews) != len(sessions[0].Windows[0].Panes) {
		t.Fatalf("captured %d panes, err=%v", len(previews), err)
	}
}

func TestParseSessions(t *testing.T) {
	sessions := ParseSessions("$1\\037work\n$2\\037personal\n")
	if len(sessions) != 2 || sessions[0].ID != "$1" || sessions[0].Name != "work" || sessions[1].Name != "personal" {
		t.Fatalf("unexpected sessions: %#v", sessions)
	}
}

func TestParseWindows(t *testing.T) {
	windows := ParseWindows("@1\\037$1\\0370\\037main\\0371\\037%2\n@2\\037$1\\0373\\037logs\\0370\\037%4\ninvalid")
	if len(windows) != 2 || windows[1].Index != 3 || windows[1].Active || windows[0].ActivePaneID != "%2" {
		t.Fatalf("unexpected windows: %#v", windows)
	}
}

func TestParsePanes(t *testing.T) {
	panes := ParsePanes("@1\\037%1\\0370\\0371\\03780\\03723\\0370\\0370\\037bash\n@1\\037%2\\0371\\0370\\03740\\03723\\03780\\0370\\037vim")
	if len(panes) != 2 || panes[0].WindowID != "@1" || panes[0].ID != "%1" || !panes[0].Active || panes[0].Index != 0 || panes[0].Width != 80 || panes[1].Command != "vim" || panes[1].Left != 80 {
		t.Fatalf("unexpected panes: %#v", panes)
	}
}

func TestWindowSwapStepsMoveWithoutReorderingOtherWindows(t *testing.T) {
	windows := []Window{{ID: "@0"}, {ID: "@1"}, {ID: "@2"}, {ID: "@3"}}
	for _, test := range []struct {
		from, to int
		want     [][2]string
	}{
		{1, 3, [][2]string{{"@1", "@2"}, {"@1", "@3"}}},
		{3, 1, [][2]string{{"@3", "@2"}, {"@3", "@1"}}},
	} {
		if got := windowSwapSteps(windows, test.from, test.to); !reflect.DeepEqual(got, test.want) {
			t.Fatalf("move %d to %d steps = %#v, want %#v", test.from, test.to, got, test.want)
		}
	}
}
