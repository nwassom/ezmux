#!/usr/bin/env bash

CURRENT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
server_version="$(tmux display-message -p '#{version}')"
major="${server_version%%.*}"
minor="${server_version#*.}"
minor="${minor%%.*}"

if (( major > 3 || (major == 3 && minor >= 8) )); then
	tmux bind-key -T prefix w new-pane -O -B single -s 'bg=#1e1e2e,fg=#cdd6f4' -S 'fg=#585b70' -x 85% -y 80% -X 7% -Y 10% -e EZMUX_FLOATING=1 -T "ezmux" "$CURRENT_DIR/bin/ezmux"
else
	printf 'ezmux: tmux server %s lacks floating-pane resize support; upgrade/restart the server to 3.8+.\n' "$server_version" >&2
	tmux bind-key -T prefix w display-popup -E -b rounded -s 'bg=#1e1e2e,fg=#cdd6f4' -S 'fg=#585b70' -w 85% -h 80% -T "ezmux" "$CURRENT_DIR/bin/ezmux"
fi
