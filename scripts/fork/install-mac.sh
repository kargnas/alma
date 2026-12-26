#!/bin/bash
set -euo pipefail

usage="usage: scripts/fork/install-mac.sh <path/to/Alma.app> <ssh-host>"
app=${1:?$usage}
host=${2:?$usage}

codesign --verify --deep --strict "$app"
signature=$(codesign -dvvv "$app" 2>&1)
if grep -q '^TeamIdentifier=not set$' <<<"$signature"; then
	echo "This build is signed ad hoc. Set ALMA_MAC_SIGN_IDENTITY and package it again." >&2
	exit 1
fi
if [ -e "$app/Contents/Resources/app-update.yml" ]; then
	echo "This build updates itself (app-update.yml). Package it without -feed-url." >&2
	exit 1
fi
cdhash=$(sed -n 's/^CDHash=//p' <<<"$signature")

stage=$(ssh "$host" mktemp -d /Applications/.alma-fork.XXXXXX)
tar -C "$(dirname "$app")" -cf - Alma.app | ssh "$host" tar -C "$stage" -xpf - || {
	ssh "$host" rm -rf "$stage"
	exit 1
}

ssh "$host" /bin/bash -s -- "$stage" "$cdhash" <<'REMOTE'
set -euo pipefail
stage=$1 cdhash=$2
new=$stage/Alma.app
target=/Applications/Alma.app
trap 'rm -rf "$stage"' EXIT

matches() {
	codesign --verify --deep --strict "$1" &&
		[ "$(codesign -dvvv "$1" 2>&1 | sed -n 's/^CDHash=//p')" = "$cdhash" ]
}
require_closed() {
	if pgrep -qf 'Applications/Alma\.app/Contents/'; then
		echo "Alma is running. The installed app was not changed." >&2
		exit 1
	fi
}
matches "$new"
require_closed

backup=$HOME/backups/alma-$(date +%Y%m%d)
[ ! -e "$backup" ] || backup=$backup-$(date +%H%M%S)
mkdir -p "$HOME/backups"
mkdir "$backup" "$backup/home"
cd "$HOME"
for data in .alma .config/alma .local/bin/alma "Library/Application Support/alma" \
	"Library/Application Support/alma-native" Library/Preferences/com.yetone.alma.plist; do
	[ -e "$data" ] || continue
	mkdir -p "$backup/home/$(dirname "$data")"
	cp -cRp "$data" "$backup/home/$data"
done

require_closed
previous=$backup/Alma.app.bak
[ ! -e "$target" ] || mv "$target" "$previous"
if ! mv "$new" "$target" || ! matches "$target"; then
	rm -rf "$target"
	[ ! -e "$previous" ] || mv "$previous" "$target"
	echo "The install failed. The previous app is back." >&2
	exit 1
fi
for pending in /Applications/.Alma.app.update-*; do
	[ ! -e "$pending" ] || mv "$pending" "$backup/"
done

plutil -extract CFBundleIdentifier raw "$target/Contents/Info.plist"
plutil -extract CFBundleShortVersionString raw "$target/Contents/Info.plist"
echo "CDHash=$cdhash"
echo "backup: $backup"
REMOTE
