#!/usr/bin/env bash
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
[[ -x "$repo/ezmux.tmux" ]] || { printf 'ezmux.tmux must be executable for TPM.\n' >&2; exit 1; }
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/mock" "$tmp/releases"

cat > "$tmp/mock/tmux" <<'EOF'
#!/usr/bin/env bash
case "$1" in
	display-message) printf '%s\n' "${MOCK_TMUX_VERSION:-3.7.0}" ;;
	show-option)
		option=
		for arg in "$@"; do option="$arg"; done
		case "$option" in
			@ezmux-key) printf '%s\n' "${MOCK_KEY:-}" ;;
			@ezmux-hints) printf '%s\n' "${MOCK_HINTS:-}" ;;
			@ezmux-background) printf '%s\n' "${MOCK_BACKGROUND:-}" ;;
			@ezmux-accent) printf '%s\n' "${MOCK_ACCENT:-}" ;;
			@ezmux-selection-bg) printf '%s\n' "${MOCK_SELECTION_BG:-}" ;;
			@ezmux-selection-fg) printf '%s\n' "${MOCK_SELECTION_FG:-}" ;;
			@ezmux-popup-width) printf '%s\n' "${MOCK_WIDTH:-}" ;;
			@ezmux-popup-height) printf '%s\n' "${MOCK_HEIGHT:-}" ;;
			*) exit 1 ;;
		esac
		;;
	bind-key) printf '%s\n' "$*" >> "$MOCK_BIND_LOG" ;;
	*) exit 1 ;;
esac
EOF
cat > "$tmp/mock/uname" <<'EOF'
#!/usr/bin/env bash
case "$1" in
	-s) printf 'Linux\n' ;;
	-m) printf 'x86_64\n' ;;
	*) exit 1 ;;
esac
EOF
cat > "$tmp/mock/curl" <<'EOF'
#!/usr/bin/env bash
if [[ "${MOCK_DOWNLOAD_FAIL:-0}" == 1 ]]; then exit 1; fi
url="$2"
dest="$4"
name="${url##*/}"
printf '%s\n' "$name" >> "$MOCK_DOWNLOAD_LOG"
if [[ "$name" == checksums.txt ]]; then
	cp "$MOCK_RELEASE_CHECKSUMS" "$dest"
else
	cp "$MOCK_RELEASE_BINARY" "$dest"
fi
EOF
chmod +x "$tmp/mock/"*
export PATH="$tmp/mock:$PATH"

make_plugin() {
	local dir="$1" contents="${2:-installed-binary}"
	mkdir -p "$dir/bin"
	cp "$repo/ezmux.tmux" "$dir/ezmux.tmux"
	printf '%s' "$contents" > "$dir/bin/ezmux"
	chmod +x "$dir/bin/ezmux"
	date +%s > "$dir/bin/.ezmux-update-check"
}

new_plugin="$tmp/new-plugin"
make_plugin "$new_plugin" old-binary
printf 'new-binary' > "$tmp/releases/ezmux_linux_amd64"
if command -v sha256sum >/dev/null 2>&1; then
	digest="$(sha256sum "$tmp/releases/ezmux_linux_amd64" | awk '{print $1}')"
else
	digest="$(shasum -a 256 "$tmp/releases/ezmux_linux_amd64" | awk '{print $1}')"
fi
printf '%s  ezmux_linux_amd64\n' "$digest" > "$tmp/releases/checksums.txt"
export MOCK_RELEASE_BINARY="$tmp/releases/ezmux_linux_amd64"
export MOCK_RELEASE_CHECKSUMS="$tmp/releases/checksums.txt"
export MOCK_DOWNLOAD_LOG="$tmp/downloads"
export MOCK_BIND_LOG="$tmp/bindings"
export MOCK_KEY=e MOCK_HINTS=off MOCK_BACKGROUND='#112233' MOCK_ACCENT='#445566'
export MOCK_SELECTION_BG='#778899' MOCK_SELECTION_FG='#aabbcc' MOCK_WIDTH=90% MOCK_HEIGHT=60%

rm -f "$new_plugin/bin/.ezmux-update-check"
MOCK_TMUX_VERSION=3.8.0 "$new_plugin/ezmux.tmux"
[[ "$(cat "$new_plugin/bin/ezmux")" == new-binary ]]
grep -q '^ezmux_linux_amd64$' "$MOCK_DOWNLOAD_LOG"
grep -q 'bind-key -T prefix e new-pane' "$MOCK_BIND_LOG"
grep -q -- '-x 90% -y 60%' "$MOCK_BIND_LOG"
grep -q 'EZMUX_POPUP_WIDTH=90%' "$MOCK_BIND_LOG"

calls="$(wc -l < "$MOCK_DOWNLOAD_LOG")"
"$new_plugin/ezmux.tmux"
[[ "$(wc -l < "$MOCK_DOWNLOAD_LOG")" == "$calls" ]]

old_tmux="$tmp/old-tmux"
make_plugin "$old_tmux"
MOCK_TMUX_VERSION=3.7.0 MOCK_WIDTH=90% MOCK_HEIGHT=60% "$old_tmux/ezmux.tmux"
grep -q 'bind-key -T prefix e display-popup' "$MOCK_BIND_LOG"
grep -q -- '-w 90% -h 60%' "$MOCK_BIND_LOG"

offline="$tmp/offline"
make_plugin "$offline"
rm -f "$offline/bin/.ezmux-update-check"
MOCK_DOWNLOAD_FAIL=1 "$offline/ezmux.tmux" 2>"$tmp/offline.err"
[[ "$(cat "$offline/bin/ezmux")" == installed-binary ]]
grep -q 'continuing with the installed binary' "$tmp/offline.err"
grep -q 'bind-key -T prefix e new-pane' "$MOCK_BIND_LOG"

bad_checksum="$tmp/bad-checksum"
make_plugin "$bad_checksum"
rm -f "$bad_checksum/bin/.ezmux-update-check"
printf '%064d  ezmux_linux_amd64\n' 0 > "$tmp/releases/checksums.txt"
MOCK_DOWNLOAD_FAIL=0 "$bad_checksum/ezmux.tmux" 2>"$tmp/checksum.err"
[[ "$(cat "$bad_checksum/bin/ezmux")" == installed-binary ]]
grep -q 'checksum verification failed' "$tmp/checksum.err"

printf 'plugin tests passed\n'
