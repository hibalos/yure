#!/bin/sh
set -eu

REPO="hibalos/yure"
INSTALL_DIR="${YURE_INSTALL_DIR:-$HOME/.local/bin}"
NO_MODIFY_PATH="${YURE_NO_MODIFY_PATH:-0}"
REQUESTED_VERSION="${YURE_VERSION:-}"
BASE_URL="${YURE_BASE_URL:-}"
TMP_DIR=""
TMP_BIN=""

cleanup() {
	if [ -n "$TMP_BIN" ] && [ -e "$TMP_BIN" ]; then
		rm -f "$TMP_BIN"
	fi
	if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
		rm -rf "$TMP_DIR"
	fi
}

trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

err() {
	printf 'yure install error: %s\n' "$1" >&2
	exit 1
}

need_cmd() {
	command -v "$1" >/dev/null 2>&1 || err "required command not found: $1"
}

detect_os() {
	raw_os="$(uname -s)"
	case "$raw_os" in
		Darwin) printf '%s\n' "darwin" ;;
		Linux) printf '%s\n' "linux" ;;
		*) err "unsupported operating system: $raw_os (supported: darwin, linux)" ;;
	esac
}

detect_arch() {
	raw_arch="$(uname -m)"
	case "$raw_arch" in
		arm64 | aarch64) printf '%s\n' "arm64" ;;
		x86_64 | amd64) printf '%s\n' "amd64" ;;
		*) err "unsupported architecture: $raw_arch (supported: arm64, amd64)" ;;
	esac
}

download() {
	url="$1"
	dest="$2"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$url" -o "$dest"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$dest" "$url"
	else
		err "neither curl nor wget is available"
	fi
}

resolve_latest_version() {
	latest_url="https://github.com/${REPO}/releases/latest"
	tag=""

	if command -v curl >/dev/null 2>&1; then
		effective_url="$(curl -fsSL -o /dev/null -w '%{url_effective}' "$latest_url" 2>/dev/null || true)"
		case "$effective_url" in
			*/releases/tag/*)
				tag="${effective_url##*/releases/tag/}"
				tag="${tag%%\?*}"
				tag="${tag%%#*}"
				;;
		esac
	elif command -v wget >/dev/null 2>&1; then
		loc="$(wget --server-response --max-redirect=0 --spider "$latest_url" 2>&1 | sed -n 's/^[[:space:]]*[Ll]ocation:[[:space:]]*//p' | tail -n 1 | tr -d '\r' || true)"
		case "$loc" in
			*/releases/tag/*)
				tag="${loc##*/releases/tag/}"
				tag="${tag%%\?*}"
				tag="${tag%%#*}"
				;;
		esac
	fi

	if [ -z "$tag" ]; then
		api_url="https://api.github.com/repos/${REPO}/releases/latest"
		api_json="$TMP_DIR/latest.json"
		if download "$api_url" "$api_json" 2>/dev/null; then
			tag="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$api_json" | head -n 1)"
		fi
	fi

	[ -n "$tag" ] || err "failed to resolve latest release tag for ${REPO}; set YURE_VERSION explicitly"
	printf '%s\n' "$tag"
}

normalize_version() {
	v="$1"
	case "$v" in
		v*) printf '%s\n' "$v" ;;
		*) printf 'v%s\n' "$v" ;;
	esac
}

compute_sha256() {
	file="$1"
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$file" | awk '{ print tolower($1) }'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$file" | awk '{ print tolower($1) }'
	else
		err "neither sha256sum nor shasum is available for checksum verification"
	fi
}

select_rc_file() {
	os_name="$1"
	shell_path="${SHELL:-}"
	case "$shell_path" in
		*/zsh) printf '%s\n' "$HOME/.zshrc" ;;
		*/bash)
			if [ -f "$HOME/.bashrc" ] || [ "$os_name" = "linux" ]; then
				printf '%s\n' "$HOME/.bashrc"
			else
				printf '%s\n' "$HOME/.bash_profile"
			fi
			;;
		*) printf '%s\n' "$HOME/.profile" ;;
	esac
}

format_export_line() {
	dir="$1"
	case "$dir" in
		"$HOME/.local/bin")
			printf '%s\n' 'export PATH="$HOME/.local/bin:$PATH"'
			;;
		"$HOME/"*)
			rel="${dir#"$HOME/"}"
			printf 'export PATH="$HOME/%s:$PATH"\n' "$rel"
			;;
		*)
			printf 'export PATH="%s:$PATH"\n' "$dir"
			;;
	esac
}

ensure_path_entry() {
	os_name="$1"
	rc_file="$(select_rc_file "$os_name")"
	export_line="$(format_export_line "$INSTALL_DIR")"
	if [ -f "$rc_file" ]; then
		if grep -Fq '# yure' "$rc_file" || grep -Fq "$export_line" "$rc_file"; then
			PATH_RC_NOTE="PATH entry already present in $rc_file"
			return 0
		fi
	fi
	rc_dir="$(dirname "$rc_file")"
	mkdir -p "$rc_dir"
	{
		printf '\n# yure\n'
		printf '%s\n' "$export_line"
	} >>"$rc_file"
	PATH_RC_NOTE="Added $INSTALL_DIR to PATH in $rc_file (restart your shell or run: . \"$rc_file\")"
}

main() {
	need_cmd uname
	need_cmd tar
	need_cmd awk
	need_cmd sed
	need_cmd grep
	need_cmd tr
	need_cmd mktemp
	need_cmd chmod
	need_cmd mv
	need_cmd cp
	need_cmd mkdir
	need_cmd dirname
	need_cmd head
	need_cmd tail

	os="$(detect_os)"
	arch="$(detect_arch)"

	TMP_DIR="$(mktemp -d 2>/dev/null || mktemp -d -t yure)"

	if [ -z "$REQUESTED_VERSION" ] || [ "$REQUESTED_VERSION" = "latest" ]; then
		ver="$(resolve_latest_version)"
	else
		ver="$(normalize_version "$REQUESTED_VERSION")"
	fi

	archive="yure_${ver}_${os}_${arch}.tar.gz"
	if [ -n "$BASE_URL" ]; then
		dl_base="$(printf '%s' "$BASE_URL" | sed 's#/*$##')"
	else
		dl_base="https://github.com/${REPO}/releases/download/${ver}"
	fi

	archive_url="${dl_base}/${archive}"
	checksums_url="${dl_base}/checksums.txt"

	printf 'Downloading yure %s (%s/%s)...\n' "$ver" "$os" "$arch"
	download "$archive_url" "$TMP_DIR/$archive" || err "failed to download $archive_url"
	download "$checksums_url" "$TMP_DIR/checksums.txt" || err "failed to download $checksums_url"

	expected_sum="$(awk -v name="$archive" '{
		f = $2
		sub(/^\*/, "", f)
		sub(/^\.\//, "", f)
		if (f == name) { print tolower($1); exit }
	}' "$TMP_DIR/checksums.txt")"
	if [ -z "$expected_sum" ]; then
		err "checksum entry for $archive not found in checksums.txt"
	fi
	if ! printf '%s\n' "$expected_sum" | grep -Eq '^[0-9a-f]{64}$'; then
		err "invalid SHA-256 entry for $archive in checksums.txt"
	fi

	actual_sum="$(compute_sha256 "$TMP_DIR/$archive")"
	if [ "$actual_sum" != "$expected_sum" ]; then
		err "SHA-256 mismatch for $archive (expected $expected_sum, got $actual_sum)"
	fi
	printf 'Verified SHA-256 for %s\n' "$archive"

	mkdir -p "$TMP_DIR/extract"
	tar -xzf "$TMP_DIR/$archive" -C "$TMP_DIR/extract" || err "failed to extract $archive"
	[ -f "$TMP_DIR/extract/yure" ] || err "extracted archive does not contain yure binary"

	mkdir -p "$INSTALL_DIR"
	TMP_BIN="$INSTALL_DIR/.yure.tmp.$$"
	cp "$TMP_DIR/extract/yure" "$TMP_BIN"
	chmod 755 "$TMP_BIN"
	mv -f "$TMP_BIN" "$INSTALL_DIR/yure"
	TMP_BIN=""

	PATH_RC_NOTE=""
	case ":$PATH:" in
		*":$INSTALL_DIR:"*)
			;;
		*)
			if [ "$NO_MODIFY_PATH" != "1" ]; then
				ensure_path_entry "$os"
			else
				PATH_RC_NOTE="Add $INSTALL_DIR to your PATH to run 'yure' directly"
			fi
			;;
	esac

	printf '\nInstalled yure %s -> %s/yure\n' "$ver" "$INSTALL_DIR"
	if [ -n "$PATH_RC_NOTE" ]; then
		printf '%s\n' "$PATH_RC_NOTE"
	fi
	printf '\nQuick start:\n'
	printf '  yure --version\n'
	printf '  yure lab\n'
	printf '  yure model status\n'
}

main "$@"
