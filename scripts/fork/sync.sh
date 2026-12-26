#!/bin/bash
# 원본의 새 릴리스를 fork에 합치고, 검사를 통과하면 포크에 push한 뒤 이 맥의 Alma를 바꾼다.
# 원본 저장소에는 아무것도 올리지 않는다. 예약 작업이 부르며, 마지막 줄이 결과다.
# --install: 합치기와 빌드를 건너뛰고, 이미 빌드한 앱의 설치만 다시 시도한다.
# 종료 코드: 0 최신이거나 설치를 시작함, 75 Alma를 쓰는 중이라 설치를 미룸, 1 실패.
set -euo pipefail

idle_minutes=10
node22=$(printf '%s\n' "$HOME"/.nvm/versions/node/v22.*/bin | sort -V | tail -1)
[ -x "$node22/node" ] || { echo "실패: Node 22가 없다"; exit 1; }
export PATH="$node22:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin"
export HUSKY=0 GIT_TERMINAL_PROMPT=0 ALMA_SKIP_NOTARIZE=1 COREPACK_ENABLE_DOWNLOAD_PROMPT=0

cd "$(dirname "$0")/../.."
app=$PWD/desktop-native/build/package/app/darwin-arm64/Alma.app
target=/Applications/Alma.app
logs=$HOME/Library/Logs/alma-fork
state=$HOME/.local/state/alma-fork
db="$HOME/Library/Application Support/alma/chat_threads.db"
mkdir -p "$logs" "$state"

fail() { echo "실패: $*"; exit 1; }
cdhash() { codesign -dvvv "$1" 2>&1 | sed -n 's/^CDHash=//p'; }
saved() { cat "$state/$1" 2>/dev/null || true; }

checks() {
	grep -Fq '"feed-url", os.Getenv("ALMA_UPDATE_URL")' desktop-native/cmd/almapack/main.go &&
		grep -Fq 'if p.feedURL != ""' desktop-native/cmd/almapack/stage.go &&
		grep -q AGENTS-fork.md AGENTS.md && grep -q AGENTS-fork.md CLAUDE.md &&
		(cd desktop-native && go test -count=1 ./cmd/almapack ./internal/nupdate ./internal/ledger) &&
		(cd desktop-native && go test -count=1 ./internal/app -run 'TestMp|TestSentMessageFloatsInOnce|TestArrivedMessageFloatsInOnce|TestEntryMotionIsEarnedNotDrawn|TestSendKey') &&
		(cd desktop-native/third_party/mygo && go test -count=1 ./internal/darwin -run TestKoreanBackspace) &&
		(cd server-go && go test -count=1 ./internal/turns -run Steer)
}

build() {
	ALMA_MAC_SIGN_IDENTITY=$(security find-identity -v -p codesigning |
		sed -nE 's/.*"(Apple Development: SANG RAK CHOI [^"]+)".*/\1/p' | head -1)
	[ -n "$ALMA_MAC_SIGN_IDENTITY" ] || return 1
	export ALMA_MAC_SIGN_IDENTITY
	pnpm install --frozen-lockfile && desktop-native/scripts/package.sh -rebuild-server -skip-feed -self-test
}

busy() {
	local working idle
	working=$(sqlite3 "file:$db?mode=ro" 'select count(*) from chat_threads where is_generating = 1') || return 0
	[ "$working" = 0 ] || return 0
	idle=$(ioreg -c IOHIDSystem -d 4 -r | sed -nE 's/.*"HIDIdleTime" = ([0-9]+).*/\1/p' | head -1)
	[ "$((${idle:-0} / 60000000000))" -lt "$idle_minutes" ]
}

sync() {
	local tag release before files
	[ "$(git branch --show-current)" = fork ] || fail "${PWD}가 fork 브랜치가 아니다"
	[ -z "$(git status --porcelain)" ] || fail "${PWD}에 커밋하지 않은 변경이 있다"
	git remote set-url --push upstream DISABLED
	git fetch -q origin || fail "포크를 받지 못했다"
	git fetch -q --no-tags upstream main || fail "원본을 받지 못했다"
	git merge -q --ff-only origin/fork || fail "로컬 fork가 origin/fork와 갈라졌다"

	# main은 원본 미러다. fast-forward가 아니면 건드리지 않는다.
	git merge-base --is-ancestor origin/main upstream/main || fail "포크의 main에 원본에 없는 커밋이 있다"
	git push -q origin upstream/main:refs/heads/main || fail "main 미러를 갱신하지 못했다"

	tag=$(git ls-remote --tags --refs upstream 'v[0-9]*' | sed 's#.*refs/tags/##' |
		grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1) || true
	[ -n "$tag" ] || fail "원본의 릴리스 태그를 찾지 못했다"
	git fetch -q --no-tags upstream "refs/tags/$tag" || fail "$tag 태그를 받지 못했다"
	release=$(git rev-parse 'FETCH_HEAD^{commit}')

	if ! git merge-base --is-ancestor "$release" HEAD; then
		before=$(git rev-parse HEAD)
		if ! git merge -q --no-ff -m "chore: 원본 $tag 병합" "$release" >"$logs/merge.log" 2>&1; then
			files=$(git ls-files -u | cut -f2 | sort -u | tr '\n' ' ')
			git merge --abort || true
			fail "$tag 병합 충돌: ${files:-$logs/merge.log}"
		fi
		if ! checks >"$logs/checks.log" 2>&1; then
			git reset -q --hard "$before"
			fail "$tag 병합 뒤 검사 실패 ($logs/checks.log)"
		fi
	fi
	git push -q origin fork || fail "fork를 push하지 못했다"

	head=$(git rev-parse HEAD)
	# 문서나 모바일 앱만 바뀌었으면 맥 앱을 다시 만들지 않는다.
	if [ ! -d "$app" ] || [ -z "$(saved built)" ] || ! git diff --quiet "$(saved built)" "$head" -- . \
		':!*.md' ':!scripts/fork' ':!android-native' ':!ios-native' ':!website' ':!.github' 2>/dev/null; then
		rm -f "$state/built"
		build >"$logs/package.log" 2>&1 || fail "빌드 실패 ($logs/package.log)"
		echo "$head" >"$state/built"
	fi
}

[ "${1:-}" = --install ] || sync

[ -n "$(saved built)" ] && [ -d "$app" ] || fail "설치할 빌드가 없다"
want=$(cdhash "$app")
version=$(plutil -extract CFBundleShortVersionString raw "$app/Contents/Info.plist")
if [ "$(cdhash "$target")" = "$want" ]; then
	echo "최신: $version"
	exit 0
fi
# 설치했는데 이전 앱으로 되돌아왔으면 같은 빌드를 다시 넣지 않는다.
[ "$(saved tried)" != "$want" ] || fail "$version 설치가 되돌려졌다 ($logs/swap.log)"
if busy; then
	echo "대기: $version 빌드 완료, Alma를 쓰지 않을 때 설치"
	exit 75
fi
echo "$want" >"$state/tried"
scripts/fork/install-local.sh "$app" || fail "$version 설치를 시작하지 못했다"
echo "설치 시작: $version"
