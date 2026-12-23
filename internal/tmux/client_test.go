package tmux

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSizeInCells(t *testing.T) {
	for _, test := range []struct {
		value string
		total int
		want  int
	}{
		{value: "70%", total: 160, want: 110},
		{value: "90", total: 160, want: 88},
		{value: "0%", total: 160, want: 1},
		{value: "invalid", total: 160, want: 1},
	} {
		if got := sizeInCells(test.value, test.total); got != test.want {
			t.Errorf("sizeInCells(%q, %d) = %d, want %d", test.value, test.total, got, test.want)
		}
	}
}

func TestTmuxSupportsFloatingPanes(t *testing.T) {
	for _, test := range []struct {
		version string
		want    bool
	}{
		{"tmux 3.7", false},
		{"tmux 3.8", true},
		{"tmux 3.8a", true},
		{"tmux 4.0", true},
		{"tmux unknown", false},
	} {
		if got := tmuxSupportsFloatingPanes(test.version); got != test.want {
			t.Errorf("tmuxSupportsFloatingPanes(%q) = %v, want %v", test.version, got, test.want)
		}
	}
}

func tmuxSupportsFloatingPanes(version string) bool {
	var major, minor int
	version = strings.TrimSpace(strings.TrimPrefix(version, "tmux "))
	if _, err := fmt.Sscanf(version, "%d.%d", &major, &minor); err != nil {
		return false
	}
	return major > 3 || major == 3 && minor >= 8
}

func requireFloatingPanes(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	version, err := exec.Command("tmux", "-V").CombinedOutput()
	if err != nil {
		t.Fatalf("tmux -V: %v: %s", err, version)
	}
	if !tmuxSupportsFloatingPanes(string(version)) {
		t.Skipf("floating-pane integration requires tmux 3.8+, found %q", strings.TrimSpace(string(version)))
	}
}

func TestResizeFloatingPaneTracksWindowResize(t *testing.T) {
	requireFloatingPanes(t)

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
	t.Setenv("EZMUX_POPUP_WIDTH", "85%")
	t.Setenv("EZMUX_POPUP_HEIGHT", "80%")

	runTmux("resize-window", "-t", "test:0", "-x", "160", "-y", "50")
	if err := (Client{}).ResizeFloatingPane("85%", "80%"); err != nil {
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

func TestResizeFloatingPaneUsesConfiguredDimensions(t *testing.T) {
	requireFloatingPanes(t)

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
	runTmux("-f", "/dev/null", "new-session", "-d", "-x", "160", "-y", "50", "-s", "test")
	t.Cleanup(func() { _ = exec.Command("tmux", "-S", socket, "kill-server").Run() })
	paneID := strings.TrimSpace(runTmux("new-pane", "-d", "-O", "-B", "single", "-x", "85%", "-y", "80%", "-X", "7%", "-Y", "10%", "-t", "test:0", "-P", "-F", "#{pane_id}", "sleep 60"))
	serverPID := strings.TrimSpace(runTmux("display-message", "-p", "#{pid}"))
	t.Setenv("TMUX", fmt.Sprintf("%s,%s,0", socket, serverPID))
	t.Setenv("TMUX_PANE", paneID)
	t.Setenv("EZMUX_FLOATING", "1")
	t.Setenv("EZMUX_POPUP_WIDTH", "70%")
	t.Setenv("EZMUX_POPUP_HEIGHT", "60%")

	if err := (Client{}).ResizeFloatingPane("70%", "60%"); err != nil {
		t.Fatal(err)
	}
	var width, height, left, top int
	_, err := fmt.Sscanf(runTmux("display-message", "-t", paneID, "-p", "#{pane_width} #{pane_height} #{pane_left} #{pane_top}"), "%d %d %d %d", &width, &height, &left, &top)
	if err != nil {
		t.Fatal(err)
	}
	if width != 110 || height != 28 || left != 25 || top != 11 {
		t.Fatalf("floating pane geometry = %dx%d at %d,%d, want 110x28 at 25,11", width, height, left, top)
	}
}

func TestSessionsBatchesTmuxQueries(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "tmux")
	if err := os.WriteFile(script, []byte(`#!/bin/sh
printf '%s\n' "$1" >> "$TMUX_CALLS"
case "$1" in
  list-sessions) printf '%s\n' '$1\037work' '$2\037personal' ;;
  list-windows) printf '%s\n' '@1\037$1\0370\037shell\0371\037%1' '@2\037$2\0370\037logs\0371\037%2' ;;
  list-panes) printf '%s\n' '@1\037%1\0370\0371\03780\03724\0370\0370\037bash' '@2\037%2\0370\0371\03780\03724\0370\0370\037vim' ;;
  *) exit 1 ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	calls := filepath.Join(dir, "calls")
	t.Setenv("TMUX_CALLS", calls)

	sessions, err := (Client{}).Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(sessions), 2; got != want {
		t.Fatalf("Sessions() returned %d sessions, want %d: %#v", got, want, sessions)
	}
	if sessions[0].Windows[0].Panes[0].ID != "%1" || sessions[1].Windows[0].Panes[0].ID != "%2" {
		t.Fatalf("windows or panes were assigned to the wrong session: %#v", sessions)
	}
	got, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if want := "list-sessions\nlist-windows\nlist-panes\n"; string(got) != want {
		t.Fatalf("tmux calls = %q, want %q", got, want)
	}
}

func TestCurrentSelectionTargetsLaunchingPane(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "tmux")
	argsFile := filepath.Join(dir, "args")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TMUX_ARGS\"\nprintf '$2 @3\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMUX_ARGS", argsFile)
	t.Setenv("TMUX_PANE", "%9")

	sessionID, windowID, err := (Client{}).CurrentSelection()
	if err != nil || sessionID != "$2" || windowID != "@3" {
		t.Fatalf("CurrentSelection() = %q, %q, %v", sessionID, windowID, err)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(args), "display-message\n-p\n-t\n%9\n#{session_id} #{window_id}\n"; got != want {
		t.Fatalf("selection query arguments = %q, want %q", got, want)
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

func TestCreateCommandsReturnCreatedIDs(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(dir, "tmux")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TMUX_ARGS\"\ncase \"$1\" in\n  new-session) printf '$77\\n' ;;\n  new-window) printf '@88\\n' ;;\n  kill-session|unlink-window) exit 0 ;;\n  *) exit 1 ;;\nesac\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TMUX_ARGS", argsFile)

	sessionID, err := (Client{}).NewSession("scratch")
	if err != nil || sessionID != "$77" {
		t.Fatalf("NewSession() = %q, %v", sessionID, err)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(args), "new-session\n-d\n-P\n-F\n#{session_id}\n-s\nscratch\n"; got != want {
		t.Fatalf("new-session arguments = %q, want %q", got, want)
	}

	windowID, err := (Client{}).NewWindow("$77", "logs")
	if err != nil || windowID != "@88" {
		t.Fatalf("NewWindow() = %q, %v", windowID, err)
	}
	args, err = os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(args), "new-window\n-d\n-P\n-F\n#{window_id}\n-t\n$77\n-n\nlogs\n"; got != want {
		t.Fatalf("new-window arguments = %q, want %q", got, want)
	}

	if err := (Client{}).KillSession("$77"); err != nil {
		t.Fatal(err)
	}
	args, err = os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(args), "kill-session\n-t\n$77\n"; got != want {
		t.Fatalf("kill-session arguments = %q, want %q", got, want)
	}

	if err := (Client{}).UnlinkWindow("$77:@88"); err != nil {
		t.Fatal(err)
	}
	args, err = os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(args), "unlink-window\n-k\n-t\n$77:@88\n"; got != want {
		t.Fatalf("unlink-window arguments = %q, want %q", got, want)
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
