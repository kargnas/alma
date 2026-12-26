#!/bin/bash
# 이 맥에 포크 앱을 설치하고 Alma를 껐다 켠다.
# Alma 안의 에이전트가 실행하면 Alma와 함께 꺼지므로, 교체는 별도 launchd 작업이 한다.
# 새 앱의 서버가 응답하지 않으면 이전 앱으로 되돌린다.
set -euo pipefail

usage="usage: scripts/fork/install-local.sh <path/to/Alma.app>"
target=/Applications/Alma.app
label=as.kargn.alma-fork-install
logs=$HOME/Library/Logs/alma-fork
health=http://127.0.0.1:23001/api/health
data="Library/Application Support/alma"

field() { codesign -dvvv "$1" 2>&1 | sed -n "s/^$2=//p"; }
valid() { codesign --verify --deep --strict "$1" && [ "$(field "$1" CDHash)" = "$2" ]; }
say() { echo "$(date '+%F %T') $*"; }

# 실행 파일 경로가 $1로 시작하는 프로세스
pids() { ps -axo pid=,command= | awk -v p="$1" 'substr($2, 1, length(p)) == p { print $1 }'; }

wait_gone() {
	local i
	for ((i = 0; i < $2; i++)); do
		[ -n "$(pids "$1")" ] || return 0
		sleep 1
	done
	return 1
}

quit_alma() {
	local p
	p=$(pids "$target/Contents/MacOS/Alma")
	# MyGo는 SIGTERM을 받으면 메뉴의 종료와 같은 절차로 끝난다.
	[ -z "$p" ] || kill -TERM $p || true
	wait_gone "$target/Contents/MacOS/Alma" 60 || return 1
	# 백그라운드 서버는 앱을 꺼도 남고, 죽이면 launchd가 다시 켠다. 앱이 켜질 때 새 서버로 다시 등록한다.
	launchctl bootout "gui/$(id -u)/com.yetone.alma.server" 2>/dev/null || true
	wait_gone "$target/Contents/" 15 && return 0
	p=$(pids "$target/Contents/")
	[ -z "$p" ] || kill -TERM $p || true
	wait_gone "$target/Contents/" 10
}

back_up() {
	local item
	mkdir -p "$1/home" || return 1
	for item in .alma .config/alma .local/bin/alma "$data" "Library/Application Support/alma-native" \
		Library/Preferences/com.yetone.alma.plist; do
		[ -e "$HOME/$item" ] || continue
		mkdir -p "$1/home/$(dirname "$item")" || return 1
		# 소켓은 복사되지 않으므로 종료 코드 대신 아래에서 대화 DB를 비교한다.
		cp -cRp "$HOME/$item" "$1/home/$item" || true
	done
	cmp -s "$HOME/$data/chat_threads.db" "$1/home/$data/chat_threads.db"
}

healthy() {
	local i
	for ((i = 0; i < $1; i++)); do
		curl -fsS -m 2 -o /dev/null "$health" 2>/dev/null && return 0
		sleep 1
	done
	return 1
}

swap() {
	local new=$1/Alma.app want=$2 backup previous
	trap "rm -rf '$1'" EXIT
	valid "$new" "$want" || { say "The staged app is not the one that was built."; exit 1; }

	say "quitting Alma"
	if ! quit_alma; then
		say "Alma did not quit. The installed app was not changed."
		open "$target"
		exit 1
	fi

	backup=$HOME/backups/alma-fork/$(date +%Y%m%d-%H%M%S)
	previous=$backup/Alma.app.bak
	if ! back_up "$backup" || ! mv "$target" "$previous"; then
		say "The backup failed. The installed app was not changed."
		open "$target"
		exit 1
	fi
	say "backup: $backup"

	if mv "$new" "$target" && valid "$target" "$want"; then
		open "$target"
		if healthy 120; then
			say "installed $(plutil -extract CFBundleShortVersionString raw "$target/Contents/Info.plist") CDHash=$want"
			# 이 스크립트가 만든 백업은 최근 3개만 둔다.
			printf '%s\n' "$HOME"/backups/alma-fork/[0-9]*-[0-9]* | sort -r | tail -n +4 |
				while IFS= read -r old; do rm -rf "$old"; done
			exit 0
		fi
		say "The new app's server did not answer."
		quit_alma || true
	fi

	[ ! -e "$target" ] || mv "$target" "$backup/Alma.app.failed"
	mv "$previous" "$target"
	open "$target"
	say "The previous app is back."
	exit 1
}

if [ "${1:-}" = --swap ]; then
	swap "$2" "$3"
fi

app=${1:?$usage}
want=$(field "$app" CDHash)
valid "$app" "$want"
team=$(field "$app" TeamIdentifier)
if [ "$team" = "not set" ] || [ "$team" != "$(field "$target" TeamIdentifier)" ]; then
	echo "This build is not signed by the installed app's team, so macOS would ask for every permission again." >&2
	exit 1
fi
if [ -e "$app/Contents/Resources/app-update.yml" ]; then
	echo "This build updates itself (app-update.yml). Package it without -feed-url." >&2
	exit 1
fi

mkdir -p "$logs"
stage=$(mktemp -d /Applications/.alma-fork.XXXXXX)
if ! cp -cRp "$app" "$stage/Alma.app" || ! valid "$stage/Alma.app" "$want" || ! cp "$0" "$stage/install-local.sh"; then
	rm -rf "$stage"
	exit 1
fi
cat >"$stage/job.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>$label</string>
	<key>ProgramArguments</key>
	<array>
		<string>/bin/bash</string>
		<string>$stage/install-local.sh</string>
		<string>--swap</string>
		<string>$stage</string>
		<string>$want</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>StandardOutPath</key>
	<string>$logs/swap.log</string>
	<key>StandardErrorPath</key>
	<string>$logs/swap.log</string>
</dict>
</plist>
PLIST
launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || true
launchctl bootstrap "gui/$(id -u)" "$stage/job.plist"
echo "Alma restarts now. Result: $logs/swap.log"
