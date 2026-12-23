#!/usr/bin/env bash

CURRENT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
binary="$CURRENT_DIR/bin/ezmux"

download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1"
	else
		printf 'ezmux: install curl or wget to download the executable.\n' >&2
		return 1
	fi
}

install_binary() {
	local os arch asset base tmp checksums expected actual
	case "$(uname -s)" in
		Darwin) os=darwin ;;
		Linux) os=linux ;;
		*) printf 'ezmux: unsupported operating system: %s\n' "$(uname -s)" >&2; return 1 ;;
	esac
	case "$(uname -m)" in
		x86_64 | amd64) arch=amd64 ;;
		aarch64 | arm64) arch=arm64 ;;
		*) printf 'ezmux: unsupported architecture: %s\n' "$(uname -m)" >&2; return 1 ;;
	esac

	asset="ezmux_${os}_${arch}"
	base="https://github.com/nwassom/ezmux/releases/latest/download"
	tmp="$binary.tmp.$$"
	checksums="$tmp.checksums"
	mkdir -p "$CURRENT_DIR/bin" || return 1
	if ! download "$base/checksums.txt" "$checksums"; then
		rm -f "$tmp" "$checksums"
		printf 'ezmux: could not download release checksums.\n' >&2
		return 1
	fi
	expected="$(awk -v asset="$asset" '$2 == asset { print $1; exit }' "$checksums")"
	if [[ ! "$expected" =~ ^[[:xdigit:]]{64}$ ]]; then
		rm -f "$tmp" "$checksums"
		printf 'ezmux: release checksum is missing or invalid for %s.\n' "$asset" >&2
		return 1
	fi
	if command -v sha256sum >/dev/null 2>&1; then
		actual="$(sha256sum "$binary" 2>/dev/null | awk '{ print $1 }')"
	elif command -v shasum >/dev/null 2>&1; then
		actual="$(shasum -a 256 "$binary" 2>/dev/null | awk '{ print $1 }')"
	else
		rm -f "$tmp" "$checksums"
		printf 'ezmux: install sha256sum or shasum to verify the download.\n' >&2
		return 1
	fi
	if [[ -x "$binary" && "$actual" == "$expected" ]]; then
		rm -f "$checksums"
		return 0
	fi
	if ! download "$base/$asset" "$tmp"; then
		rm -f "$tmp" "$checksums"
		printf 'ezmux: could not download the %s release binary.\n' "$asset" >&2
		return 1
	fi
	if command -v sha256sum >/dev/null 2>&1; then
		actual="$(sha256sum "$tmp" | awk '{ print $1 }')"
	else
		actual="$(shasum -a 256 "$tmp" | awk '{ print $1 }')"
	fi
	rm -f "$checksums"
	if [[ "$actual" != "$expected" ]]; then
		rm -f "$tmp"
		printf 'ezmux: checksum verification failed for %s.\n' "$asset" >&2
		return 1
	fi
	chmod +x "$tmp" && mv "$tmp" "$binary"
}

check_binary() {
	local check_file="$CURRENT_DIR/bin/.ezmux-update-check" now last tmp
	now="$(date +%s)"
	last="$(cat "$check_file" 2>/dev/null)"
	if [[ "$last" =~ ^[0-9]+$ ]] && (( now >= last && now - last < 86400 )); then
		return 0
	fi
	if ! install_binary; then
		printf '%s\n' "$now" > "$check_file.tmp.$$" && mv "$check_file.tmp.$$" "$check_file"
		if [[ -x "$binary" ]]; then
			printf 'ezmux: update check failed; continuing with the installed binary.\n' >&2
			return 0
		fi
		return 1
	fi
	tmp="$check_file.tmp.$$"
	printf '%s\n' "$now" > "$tmp" && mv "$tmp" "$check_file"
}

if [[ ! -x "$binary" ]]; then
	if ! install_binary; then
		printf 'ezmux: plugin could not be initialized; see the install instructions in the README.\n' >&2
	else
		date +%s > "$CURRENT_DIR/bin/.ezmux-update-check.tmp.$$" && mv "$CURRENT_DIR/bin/.ezmux-update-check.tmp.$$" "$CURRENT_DIR/bin/.ezmux-update-check"
	fi
elif ! check_binary; then
	printf 'ezmux: plugin could not be initialized; see the install instructions in the README.\n' >&2
fi

if [[ -x "$binary" ]]; then
	server_version="$(tmux display-message -p '#{version}')"
	major="${server_version%%.*}"
	minor="${server_version#*.}"
	minor="${minor%%.*}"
	key="$(tmux show-option -gqv @ezmux-key)"
	key="${key:-w}"
	hints="$(tmux show-option -gqv @ezmux-hints)"
	background="$(tmux show-option -gqv @ezmux-background)"
	accent="$(tmux show-option -gqv @ezmux-accent)"
	selection_bg="$(tmux show-option -gqv @ezmux-selection-bg)"
	selection_fg="$(tmux show-option -gqv @ezmux-selection-fg)"
	popup_width="$(tmux show-option -gqv @ezmux-popup-width)"
	popup_height="$(tmux show-option -gqv @ezmux-popup-height)"
	background="${background:-#1e1e2e}"
	accent="${accent:-#89dceb}"
	selection_bg="${selection_bg:-#313244}"
	selection_fg="${selection_fg:-#cdd6f4}"
	popup_width="${popup_width:-85%}"
	popup_height="${popup_height:-80%}"
	[[ "$popup_width" =~ ^[1-9][0-9]*%?$ ]] || popup_width=85%
	[[ "$popup_height" =~ ^[1-9][0-9]*%?$ ]] || popup_height=80%
	theme_env=(-e "EZMUX_HINTS=$hints" -e "EZMUX_BACKGROUND=$background" -e "EZMUX_ACCENT=$accent" -e "EZMUX_SELECTION_BG=$selection_bg" -e "EZMUX_SELECTION_FG=$selection_fg" -e "EZMUX_POPUP_WIDTH=$popup_width" -e "EZMUX_POPUP_HEIGHT=$popup_height")

	if (( major > 3 || (major == 3 && minor >= 8) )); then
		tmux bind-key -T prefix "$key" new-pane -O -B single -s "bg=$background,fg=$selection_fg" -S 'fg=#585b70' -x "$popup_width" -y "$popup_height" -X 7% -Y 10% -e EZMUX_FLOATING=1 "${theme_env[@]}" -T "ezmux" "\"$binary\""
	else
		tmux bind-key -T prefix "$key" display-popup -E -b rounded -s "bg=$background,fg=$selection_fg" -S 'fg=#585b70' -w "$popup_width" -h "$popup_height" "${theme_env[@]}" -T "ezmux" "\"$binary\""
	fi
fi
