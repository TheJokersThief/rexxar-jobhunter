#!/bin/sh
# Installs or upgrades the Rexxar jobhunter server from a GitHub release.
#
# It puts the program in ~/.local/bin and makes ~/.local/share/rexxar for the
# data. It does not use sudo, does not make a service and does not open the
# database. Run it again to upgrade.
#
# REXXAR_RELEASE_URL selects the release to install, for example
# https://github.com/TheJokersThief/rexxar-jobhunter/releases/download/v1.2.3
#
# All code is in functions and the last line starts it, so that a download that
# stops in the middle runs nothing.
set -eu

say() { printf '%s\n' "$*"; }

die() {
	printf 'install.sh: %s\n' "$*" >&2
	exit 1
}

# download <name> puts one file of the release in the temporary directory.
download() {
	curl -fsSL -o "$tmp/$1" "$base/$1"
}

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1"
	else
		shasum -a 256 "$1"
	fi | awk '{print $1}'
}

# verify <name> stops the script unless checksums.txt has the checksum of the file.
verify() {
	want=$(awk -v name="$1" '$2 == name {print $1}' "$tmp/checksums.txt")
	[ -n "$want" ] || die "checksums.txt has no checksum for $1. Nothing was installed."
	[ "$(sha256_of "$tmp/$1")" = "$want" ] ||
		die "the checksum of $1 is wrong. Nothing was installed."
}

# confirm <question> asks on the terminal, because standard input is the script
# itself in "curl | sh". The answer is no if there is no terminal.
confirm() {
	[ -t 1 ] && (: </dev/tty) 2>/dev/null || return 1
	printf '%s [y/N] ' "$1" >/dev/tty
	answer=
	read -r answer </dev/tty || return 1
	case $answer in
	[yY] | [yY][eE][sS]) return 0 ;;
	*) return 1 ;;
	esac
}

# wants_skill <product> <skills directory> asks if the skill must go there.
wants_skill() {
	confirm "Copy the rexxar-setup skill for $1 into $2?" || return 1
	target=$2/rexxar-setup/SKILL.md
	if [ -e "$target" ] && ! cmp -s "$target" "$tmp/$skill"; then
		confirm "$target is different from the new skill. Overwrite it?" || return 1
	fi
}

install_skill() {
	mkdir -p "$1/rexxar-setup"
	cp "$tmp/$skill" "$1/rexxar-setup/SKILL.md"
	say "Installed the rexxar-setup skill in $1/rexxar-setup."
}

main() {
	[ -n "${HOME:-}" ] || die "HOME is not set."
	command -v curl >/dev/null 2>&1 || die "curl is necessary."
	command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 ||
		die "sha256sum or shasum is necessary."

	case $(uname -s) in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) die "there is a release for Linux and macOS only. See the Docker Compose instructions." ;;
	esac
	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) die "there is no release for the processor $(uname -m)." ;;
	esac

	base=${REXXAR_RELEASE_URL:-https://github.com/TheJokersThief/rexxar-jobhunter/releases/latest/download}
	archive=rexxar-server_${os}_${arch}.tar.gz
	skill=rexxar-setup-SKILL.md
	bin=$HOME/.local/bin
	data=$HOME/.local/share/rexxar

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	trap 'exit 1' HUP INT TERM

	say "Downloading $archive"
	download checksums.txt || die "cannot download checksums.txt from $base."
	download "$archive" || die "cannot download $archive from $base."
	verify "$archive"
	mkdir "$tmp/unpacked"
	tar -xzf "$tmp/$archive" -C "$tmp/unpacked" rexxar-server

	# Releases before the installer have no skill.
	have_skill=false
	if download "$skill" 2>/dev/null; then
		verify "$skill"
		have_skill=true
	else
		say "This release has no rexxar-setup skill."
	fi

	claude=false
	codex=false
	if $have_skill; then
		if wants_skill "Claude Code" "$HOME/.claude/skills"; then claude=true; fi
		if wants_skill "Codex" "$HOME/.agents/skills"; then codex=true; fi
	fi

	upgrade=false
	if [ -e "$bin/rexxar-server" ]; then upgrade=true; fi
	mkdir -p "$bin"
	# The data is private. An existing directory keeps its permissions.
	(umask 077 && mkdir -p "$data")
	# A rename replaces the program in one step, also while it runs.
	cp "$tmp/unpacked/rexxar-server" "$bin/.rexxar-server.new"
	chmod 755 "$bin/.rexxar-server.new"
	mv -f "$bin/.rexxar-server.new" "$bin/rexxar-server"

	if $claude; then install_skill "$HOME/.claude/skills"; fi
	if $codex; then install_skill "$HOME/.agents/skills"; fi

	say ""
	if $upgrade; then
		say "Upgraded $bin/rexxar-server. If the server runs, stop it and start it again."
	else
		say "Installed $bin/rexxar-server."
	fi
	say "Start the server with this command:"
	say ""
	say "  \"$bin/rexxar-server\" -db \"$data/rexxar.db\""
	say ""
	say "Then open http://127.0.0.1:8080"
}

main "$@"
