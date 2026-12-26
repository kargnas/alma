#!/bin/bash
# 이 맥에 포크 앱을 설치하고 Alma를 껐다 켠다.
# Alma를 쓰는 중이면 10분까지 기다린다. 그래도 쓰는 중이면 알리고 15초 뒤에 강제로 바꾼다.
# --now: 기다리지 않는다. 쓰는 중이면 알리고 15초 뒤에 바꾼다.
# Alma 안의 에이전트가 실행하면 Alma와 함께 꺼지므로, 교체는 별도 launchd 작업이 한다.
# 새 앱의 서버가 응답하지 않으면 이전 앱으로 되돌린다.
set -euo pipefail

usage="usage: scripts/fork/install-local.sh <path/to/Alma.app> [--now]"
wait_minutes=10
idle_minutes=10
notice_seconds=15
target=/Applications/Alma.app
label=as.kargn.alma-fork-install
logs=$HOME/Library/Logs/alma-fork
state=$HOME/.local/state/alma-fork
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

signal() {
	local p
	p=$(pids "$2")
	[ -z "$p" ] || kill "-$1" $p || true
}

busy() {
	local working idle
	working=$(sqlite3 "file:$HOME/$data/chat_threads.db?mode=ro" 'select count(*) from chat_threads where is_generating = 1') || return 0
	[ "$working" = 0 ] || return 0
	idle=$(ioreg -c IOHIDSystem -d 4 -r | sed -nE 's/.*"HIDIdleTime" = ([0-9]+).*/\1/p' | head -1)
	[ "$((${idle:-0} / 60000000000))" -lt "$idle_minutes" ]
}

announce() {
	local title="Alma가 ${notice_seconds}초 뒤에 다시 켜집니다" text
	text="$(scutil --get ComputerName)에 새 버전 $1을 설치합니다."
	say "still in use, installing in ${notice_seconds}s"
	osascript -e 'on run argv' -e 'display notification (item 2 of argv) with title (item 1 of argv) sound name "Glass"' \
		-e 'end run' "$title" "$text" || say "The on-screen notice failed."
	zsh "$HOME/.agents/skills/ntfy-push/scripts/send.zsh" --max-time 10 -o /dev/null --url-query "title=$title" \
		--url-query priority=high --url-query tags=hourglass \
		--url-query "icon=https://github.com/kargnas.png?size=256" --data-binary "$text" || say "The push failed."
}

wait_until_idle() {
	local deadline=$((SECONDS + $1 * 60))
	while busy; do
		if [ "$SECONDS" -ge "$deadline" ]; then
			announce "$2"
			sleep "$notice_seconds"
			return
		fi
		sleep 10
	done
}

quit_alma() {
	# MyGo는 SIGTERM을 받으면 메뉴의 종료와 같은 절차로 끝난다. 플러그인이 종료를 막으면 끝나지 않는다.
	signal TERM "$target/Contents/MacOS/Alma"
	wait_gone "$target/Contents/MacOS/Alma" 60 || signal KILL "$target/Contents/MacOS/Alma"
	# 백그라운드 서버는 앱을 꺼도 남고, 죽이면 launchd가 다시 켠다. 앱이 켜질 때 새 서버로 다시 등록한다.
	launchctl bootout "gui/$(id -u)/com.yetone.alma.server" 2>/dev/null || true
	wait_gone "$target/Contents/" 15 && return 0
	signal TERM "$target/Contents/"
	wait_gone "$target/Contents/" 10 && return 0
	signal KILL "$target/Contents/"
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
	wait_until_idle "$3" "$(plutil -extract CFBundleShortVersionString raw "$new/Contents/Info.plist")"

	mkdir -p "$state"
	echo "$want" >"$state/tried"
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
	swap "$2" "$3" "$4"
fi

app=${1:?$usage}
case "${2:-}" in
	'') ;;
	--now) wait_minutes=0 ;;
	*) echo "$usage" >&2; exit 1 ;;
esac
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
		<string>$wait_minutes</string>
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
echo "Alma restarts when it is not in use, or after $wait_minutes minutes at the latest. Result: $logs/swap.log"
