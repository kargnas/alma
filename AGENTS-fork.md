# AGENTS-fork.md

`kargnas/alma`는 `yetone/alma`의 개인 포크다. 사용자는 코딩하지 않는다. 원본 합치기, 수정, 빌드, 설치는 모두 에이전트가 한다. 코드 규칙은 원본의 [CLAUDE.md](CLAUDE.md)를 따른다. 이 문서와 다르면 이 문서가 우선한다.

동기화, 충돌 해결, 패치 관리의 공통 절차는 `fork-upstream-sync-and-auto-install` 스킬을 따른다. 이 문서에는 이 저장소에만 해당하는 규칙과 패치 목록을 적는다.

## 운영 기준

- 운영 브랜치: fork
- main 미러: upstream/main
- 받는 대상: 원본의 최신 `v<숫자>` 릴리스 태그
- 마지막 반영: `git fetch origin && git fetch --no-tags upstream` 뒤에 `git log -1 --format='%H %s' "$(git merge-base origin/fork upstream/main)"`이 출력하는 원본 커밋
- PR 머지 방식: merge commit
- push 담당: 한 번에 한 기기의 한 스레드. 예약 작업도 `fork`를 push하므로 push하기 전에 항상 fetch한다.

`main`에는 포크 커밋을 넣지 않는다. 포크의 수정과 PR은 모두 `fork`로 보낸다. 2026-12-26 이전의 포크 `main`은 `archive/main-ddfa1adb0`에 있다.

## 하지 않는 것

- CLAUDE.md의 "Releasing"은 원본 관리자용이다. 이 저장소에서는 `package.json`의 `version`을 올리지 않고 `v*` 태그를 push하지 않는다. `v*` 태그를 push하면 `release.yml`이 원본의 릴리스 저장소에 배포를 요청한다. 포크의 릴리스는 아래 "릴리스와 자동 업데이트"대로 `kargnas/alma-releases`가 만든다.
- 원본 저장소에는 PR, 이슈, 댓글을 올리지 않는다. 사용자가 그 건을 지목해 올리라고 했을 때만 올린다. `gh`는 기본으로 원본을 고르므로 항상 `--repo kargnas/alma`를 붙인다.
- 이 저장소는 공개다. 커밋 이메일은 계정의 GitHub `noreply` 주소를 쓴다. 기기 이름, 내부 주소, 폰 정보, 키의 값은 커밋과 문서에 적지 않는다.
- GitHub 웹이나 API로 머지하면 계정의 공개 이메일이 머지 커밋에 남는다. 머지 커밋은 로컬에서 만들어 push한다.
- 포크만의 변경은 설치와 유지에 필요한 것과 사용자가 요청한 수정으로 한정한다.

## 수정 추가하기

1. 코딩하기 전에 `yetone/alma`와 `yetone/alma-releases`에서 `gh search issues`와 `gh search prs`로 같은 문제를 찾는다. 검색어는 단어마다 따로 넣는다. 여러 단어를 따옴표로 묶으면 그 문구와 똑같은 글만 나온다.
2. `origin/fork`에서 작업 브랜치를 만들어 고친다. "원본과 다른 부분"에 목적과 지울 조건, 위치, 원본 검색 결과, 확인 명령을 적는다. 자동 병합을 막아야 하는 확인 명령은 `scripts/fork/sync.sh`의 `checks`에도 넣는다.
3. `fork`로 PR을 열고, 검사가 통과하면 로컬에서 머지해 push한다.

사용자가 원본에도 올리라고 하면 `upstream/main`에서 따로 브랜치를 만들어 그 수정만 담는다. 포크 전용 파일은 넣지 않는다. 같은 커밋을 `fork`에도 머지해야 원본이 받아들인 뒤에 충돌이 적다. 원본 PR이 열려 있는 동안에는 그 브랜치와 그림을 담은 브랜치를 지우지 않는다.

## 원본과 다른 부분

원본을 합칠 때마다 아래 확인 명령을 저장소 맨 위에서 모두 실행한다.

### 맥과 윈도우 앱은 kargnas/alma-releases에서만 업데이트한다

- 목적: 설치된 포크 앱이 포크의 릴리스로 스스로 업데이트하고, 원본 배포판으로는 바뀌지 않게 한다. 포크가 자기 빌드를 배포하는 동안 유지한다.
- 위치: `desktop-native/cmd/almapack/main.go`의 `-feed-url` 기본값이 `https://github.com/kargnas/alma-releases/releases/latest/download/`이다. 이 주소가 앱의 `app-update.yml`에 들어가고, 앱은 그 아래의 `latest-mac.yml`과 `latest.yml`만 읽는다. 포크의 릴리스 번호가 앱의 버전 비교(`internal/nupdate/feed.go`의 `Compare`)에서 계속 올라가는지는 `desktop-native/internal/nupdate/fork_version_test.go`가 확인한다.
- 원본 검색(2026-12-28): `yetone/alma`와 `yetone/alma-releases`에서 "update url", "custom update server", "self-hosted update", "ALMA_UPDATE_URL", "fork release", "update feed"를 찾았고 포크가 자기 업데이트 주소를 쓰는 이슈와 PR이 없었다.
- 확인: `timeout 10s grep -Fq '"https://github.com/kargnas/alma-releases/releases/latest/download/"' desktop-native/cmd/almapack/main.go && (cd desktop-native && go test -count=1 -run TestForkReleaseVersionsCompareUpward ./internal/nupdate)`가 0으로 끝난다.

### 안드로이드 앱의 ID와 이름이 다르다

- 목적: 서명이 다른 원본 앱 `me.yetone.alma`를 지우지 않고 나란히 설치한다. 이름이 달라야 홈 화면에서 구별된다.
- 위치: `android-native/app/build.gradle.kts`의 `applicationId`, `google-services.json`의 `package_name`, `src/main/res/xml/shortcuts.xml`의 `targetPackage` 두 곳, `src/main/AndroidManifest.xml`의 `android:label` 네 곳. 코드의 패키지 이름(`namespace`)은 원본 그대로다.
- 원본 검색(2026-12-26): 두 저장소에서 "applicationId"를 찾았고 결과가 없었다.
- 확인: `(cd android-native/app && timeout 10s grep -cE '"as\.kargn\.alma"|label="Alma Fork"' build.gradle.kts google-services.json src/main/AndroidManifest.xml src/main/res/xml/shortcuts.xml)`이 차례로 1, 1, 4, 2를 출력한다.

### 안드로이드 앱은 스스로 업데이트하지 않는다

- 목적: 앱이 원본 APK를 내려받아 설치하려 하지 않게 한다.
- 위치: `app/RootView.kt`의 `UpdateNote()` 호출과 `settings/SettingsView.kt`의 `UpdateRow()` 호출, "Download updates on Wi-Fi" 행이 없다. 함수 본문은 원본을 합칠 때 충돌이 적도록 그대로 둔다.
- 원본 검색(2026-12-26): 맥 앱 항목과 같다.
- 확인: 릴리스 APK를 만든 뒤 `unzip -p android-native/app/build/outputs/apk/release/app-release.apk 'classes*.dex' | grep -ac 'api.github.com/repos/yetone/alma-releases'`가 0을 출력한다.

### 여권형 폴더블을 펼친 화면이 iPhone Duo와 같다

- 목적: 안쪽 화면이 가로로 넓은 여권형 폴더블(갤럭시 Z 폴드 8 등)을 펼치면 iOS 앱이 iPhone Duo에서 쓰는 배치로 보인다. 원본은 태블릿과 같은 두 칸 화면을 보여 준다. 안쪽 화면이 세로로 긴 폴더블(폴드 7 등)은 비율이 맞지 않아 원본 그대로 둔다. 태블릿, 일반 폰, 접은 화면도 원본 그대로다. 원본이 안드로이드 폴더블에 Duo의 배치를 넣으면 원본 코드로 바꾸고 이 항목을 지운다.
- 구분: `threads/FoldHome.kt`의 `isOpenPassport`가 기종 이름이나 창 크기가 아니라 기기를 보고 정한다. 힌지 각도 센서가 있고, 지금 쓰는 내장 화면이 만들어진 방향 그대로 잰 픽셀(`Display.Mode`)에서 가로가 세로보다 길어야 한다. 이 값은 폰을 돌리거나 반쯤 접거나 창을 나눠도 바뀌지 않는다.
- 규칙: 창이 가로로 길면 목록, 페이지, 단추 레일이 나란히 선다. 세로로 길면 페이지가 화면 전체를 쓰고 목록이 그 위로 미끄러져 나온다. 세로 힌지로 반쯤 접으면 목록과 페이지가 힌지 양쪽에 선다. 크기는 iPhone Duo에서 잰 값이다. 바꿀 때는 iOS의 `DuoHome.swift`와 `ThreadsView.swift`를 먼저 본다.
- 위치: 포크의 코드는 `android-native/app/src/main/java/me/yetone/alma/` 아래의 새 파일에 있다. 배치 규칙과 크기는 `threads/FoldLayout.kt`, 화면은 `threads/FoldHome.kt`, 레일은 `design/PageRail.kt`, 홈의 레일 단추는 `personal/PersonalRail.kt`다. 원본 파일은 이 코드를 부르는 곳만 고쳤다. `threads/ThreadsView.kt`가 `SplitHome`보다 먼저 `FoldHome`을 고르고, `design/Ios.kt`의 `NavBar`가 단추를 레일로 보낸다. 나머지는 `timeout 10s grep -rnE 'LocalFoldList|LocalPageRail|LocalLevelFoot|LocalInRail|pageRail\(' android-native/app/src/main`으로 찾는다. 이 값들은 `FoldHome` 안에서만 채워지므로 다른 화면은 바뀌지 않는다.
- 원본을 합친 뒤: 원본이 `SplitHome`이나 페이지의 상단 단추를 바꿨으면 `FoldHome`에도 필요한지 본다. 두 화면은 코드를 나누어 쓰지 않는다.
- 원본 검색(2026-12-28): `yetone/alma`와 `yetone/alma-releases`에서 "fold", "foldable", "unfold", "unfolded", "z fold", "duo", "rail", "tablet", "flip", "hinge"를 찾았다. 폴드 7을 펼칠 때 목록이 겹친다는 이슈(alma-releases 864번)는 Discord로 옮겨져 닫혔고, 폴더블을 Duo처럼 배치하자는 이슈와 PR은 없었다.
- 확인: `(cd android-native && ./gradlew :app:testDebugUnitTest --tests '*FoldLayoutTest*')`가 0으로 끝난다. 구분하는 코드를 바꿨으면 힌지가 있는 에뮬레이터 두 대에서 `FoldShapeTest`도 돌린다. 안쪽 화면은 2448x1848(폴드 8)과 1968x2184(폴드 7)다.
- 눈으로 확인할 때: debug 빌드는 `adb shell am start -n as.kargn.alma/me.yetone.alma.app.AlmaActivity -e ALMA_DEV_SCREEN fold -e ALMA_DEV_FOLD_OPEN chat`으로 연결 없이 예시 화면을 연다. `chat` 대신 `list`, `agents`, `agent`, `home`을 쓸 수 있다. 에뮬레이터에는 힌지 기능 표시가 없으므로 `-e ALMA_DEV_DUO 1`을 더한다.

### 툴 모델은 최신 Luna나 최신 Haiku로 자동 선택된다

- 목적: 툴 모델을 정하지 않아도 화면 기록 요약, 채팅 제목, 메모리 정리가 최신 소형 모델로 실행된다. 원본은 지난 세대 모델의 ID만 찾으므로, 프록시의 모델 목록에 그 ID가 없으면 툴 모델이 비고 이 작업들이 실행되지 않는다. 원본이 모델 목록에서 최신 소형 모델을 고르게 되면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치: `server-go/internal/toolmodel/toolmodel.go`의 `smallFamilies`, `newestSmallModel`, `fallbackModels`와 `electron/tool-model.ts`의 `SMALL_FAMILIES`, `newestSmallModel`, `FALLBACK_TOOL_MODELS`. 두 서버가 같은 답을 내야 하므로 항상 함께 고친다. 모델 목록이 없는 provider는 `fallbackModels`의 ID를 쓰므로, 새 세대가 나오면 이 값을 올린다.
- 원본 검색(2026-12-26): `yetone/alma`와 `yetone/alma-releases`에서 "tool model", "haiku", "luna", "gpt-4o-mini", "auto-detect"를 찾았고 관련 이슈와 PR이 없었다.
- 확인: `(cd server-go && go test -count=1 ./internal/toolmodel) && pnpm exec vitest run electron/tool-model.test.ts`가 0으로 끝난다.

### 맥 앱에서 이어서 친 한글이 한 번에 취소된다

- 목적: 조합 없이 앞 글자를 바꿔 가며 입력한 한글을 `Cmd+Z` 한 번에 취소한다. 원본은 자모를 하나씩 되돌린다. 원본이 같은 문제를 고치면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치: `desktop-native/third_party/mygo/ui/editor_input.go`에서 이어서 친 한글을 실행 취소 한 단계로 묶는 부분. 테스트는 `ui/ime_end_test.go`의 `TestKoreanTypingUndoes`다.
- 원본 검색(2026-12-26): `yetone/alma`와 `yetone/alma-releases`에서 "IME", "composition", "korean", "hangul", "marked", "input method", "pinyin", "输入法", "한글"을, `egoist/mygo`에서 "IME", "input method", "Korean", "composition", "marked text", "interpretKeyEvents", "preedit"를 찾았고 같은 문제를 다룬 이슈와 PR이 없었다. 조합하던 글자가 다시 입력되는 문제는 [yetone/alma#422](https://github.com/yetone/alma/pull/422)로 원본에 들어갔고, 실행 취소 부분은 별개의 변경이라 그 PR에 넣지 않았다.
- 확인: `(cd desktop-native/third_party/mygo && go test -count=1 ./ui -run TestKoreanTypingUndoes)`가 0으로 끝난다.
- 입력기로 직접 확인할 때: 2벌식은 로그인한 뒤 처음에는 밑줄 없이 조합한다. Alma를 켜고 처음 친 글자 바로 뒤에 `Cmd+K`, `Esc`를 누르면 그 뒤로 Alma에서 밑줄로 조합한다. 두 방식의 호출이 다르므로 가상 머신에서 둘 다 확인한다. 가상 머신을 다시 시작하면 처음 방식으로 돌아간다. 입력기 프로세스만 다시 띄우면 돌아가지 않는다.

### 봇 제안을 그 대화에서 승인한다

- 목적: 봇이 `alma bot propose`로 올린 제안을 그 대화의 입력창 위와 사이드바에서 바로 찾아 승인하거나 무시한다. 원본은 설정의 "봇과 룸"에서만 승인할 수 있다. 원본이 대화 안에서 승인하게 만들면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치:
  - `desktop-native/internal/app/bots_proposals.go`에 카드, 사이드바 행, 결정 함수가 있다. `messages_edit.go`의 `msgAboveComposer`, `bots_chat.go`의 `sbBotsGroups`, `settings_bots.go`가 이것을 부른다. "모든 컴퓨터" 채팅 목록(`rc_allhosts.go`의 `rcAllSection`)은 봇이 없어도 제안이 있으면 봇 영역을 보여 준다.
  - `server-go/internal/server/bots.go`의 `proposalThread`가 룸의 숨은 스레드를 그 룸으로 바꾼다. `server-go/internal/bots/routes.go`가 제안을 저장할 때와 읽을 때 이것을 부른다.
- 원본 검색(2026-12-27): `yetone/alma`와 `yetone/alma-releases`에서 "proposal", "propose", "bot approve", "pending bot"을 찾았고 #69 말고는 관련 이슈와 PR이 없었다.
- 확인: `(cd server-go && go test -count=1 ./internal/server -run 'BotProposal|BotHTTPMutations') && (cd desktop-native && go test -count=1 ./internal/app -run 'BotProposal|SidebarProposal')`가 0으로 끝난다.

### 보드 동기화가 채팅마다 보드를 제안하고, 확인한 뒤에만 카드를 만든다

- 목적: "에이전트에서 동기화"를 누르면 창이 열린다. 창은 연결된 컴퓨터의 보드에 이미 카드가 있는 채팅을 따로 보여 주고, 나머지 채팅을 폴더와 툴 모델이 고른 보드 칸에 담는다. 사용자가 확인해야 카드가 생긴다. 원본은 누른 보드에 채팅을 바로 넣는다. 원본이 여러 보드로 나눠 제안하게 되면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치: 서버는 `server-go/internal/board/suggest.go`, `gather.go`, `routes.go`의 `gather/suggest`와 `gather`, `internal/herdr/asked.go`다. 맥 앱과 웹 UI는 `desktop-native/internal/app/bd_sync.go`와 `bd_sync_plan.go`, 안드로이드는 `agents/BoardSync.kt`와 `BoardSyncSheet.kt`다. 두 앱의 계산은 같아야 하므로 함께 고친다. 동작은 [docs/board.md](docs/board.md)의 "From the agents"에 있다.
- 원본의 오토파일럿은 카드 하나에서 채팅을 여러 개 띄우고 첫 채팅만 카드에 연결한다. `suggest.go`의 `loose`가 `internal/autopilot/panes.go`의 `Panes`로 나머지 채팅도 카드가 있는 것으로 본다. 다른 컴퓨터의 오토파일럿이 띄운 둘째 이후의 채팅은 구별하지 못해 제안에 나올 수 있다.
- iOS와 `alma board gather`에는 창이 없다. 그 보드의 것이 확실한 채팅만 넣고, 워크스페이스나 폴더가 없는 보드에는 넣지 않는다. Node 서버(`electron/board`)에는 제안 기능이 없다.
- 원본 앱을 쓰는 컴퓨터는 카드가 있는지만 검사한다. 제안 경로가 없어서 그 컴퓨터의 보드에는 카드를 넣지 못한다.
- 원본 검색(2026-12-27): `yetone/alma`와 `yetone/alma-releases`에서 "board gather", "sync agents board", "gather", "sync from agents", "board suggest", "kanban"을 찾았고 같은 문제를 다룬 이슈와 PR이 없었다.
- 확인: `(cd server-go && go test -count=1 ./internal/board) && (cd desktop-native && go test -count=1 ./internal/app -run TestSync) && (cd android-native && ./gradlew :app:testDebugUnitTest --tests '*BoardSyncTest*')`가 0으로 끝난다.

### "모든 컴퓨터"와 워크스페이스가 하나인 컴퓨터에도 워크스페이스 필터가 있다

- 목적: 원본의 Herdr 사이드바는 한 컴퓨터에 워크스페이스가 2개 이상일 때만 필터 아이콘의 메뉴에 워크스페이스 목록과 "워크스페이스 스타일", "워크스페이스 정렬"을 보여 주고, "모든 컴퓨터"에서는 워크스페이스를 고를 수 없다. 포크는 1개일 때도 보여 주고, "모든 컴퓨터"에서는 모든 컴퓨터의 워크스페이스를 합쳐 보여 준다. 필터에서 연 메뉴와 폴더, 워크트리 창도 그 워크스페이스가 있는 컴퓨터에서 실행된다. 원본이 "모든 컴퓨터"에 필터를 넣으면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치: `desktop-native/internal/app` 아래에 있다.
  - `hds_allhosts.go`의 `hdsFilterSel`이 모든 컴퓨터의 스냅샷을 하나로 합치고, 필터 화면(`hds_filter.go`, `hds_wsstyle.go`, `hds_sidebar.go`의 `hdsWorkspaceBar`)은 원본 것을 그대로 쓴다. 합친 것의 컴퓨터 ID는 `hdsAllID`이고, 워크스페이스 ID는 컴퓨터 ID와 원래 ID를 묶은 것이다. `hdsOwner`가 이것을 다시 나눈다. 원본은 나중에나 완료로 치운 채팅을 대기 표시에서 빼므로, 합친 것에도 `DoneTabs`와 `Pane.Parent`를 같은 방식으로 묶어 넣는다.
  - `hds_filter.go`의 `hdsOneSpace`, `hdsFilterMenu`, `hdsHeaderName`, `hdsGroupItems`가 `hdsFilterSel`의 결과를 쓴다. `hdsManageSub`는 고른 워크스페이스가 있는 컴퓨터를 찾아 "관리" 메뉴에 넘긴다. "읽지 않은 항목만" 옆의 수는 목록에 나온 모든 컴퓨터의 합이고, "모두 읽음으로 표시"는 원본처럼 선택된 컴퓨터에만 적용된다.
  - `hds_state.go`의 `hdsProject`와 `hdsSetProject`가 "모든 컴퓨터"의 선택을 컴퓨터별 선택과 따로 저장한다. `hds_pick.go`와 `nt_follow.go`가 이것을 쓴다.
  - 메뉴와 확인 창의 컴퓨터는 원본의 `hdsCtxMenu.host`, `hdsPending.host`, `askHost`가 정한다. 포크는 `hdsFolders`와 `hdsWorktreeDlg`에도 `host`를 넣었고, `hdsChatDialogs`의 `here`로 확인 창의 컴퓨터가 나머지 창으로 이어지지 않게 한다. `hdsOnHost`는 컴퓨터가 목록에서 사라졌을 때 선택된 컴퓨터를 대신 쓰지 않도록 원본의 함수 대신 `hds_allhosts.go`에 있다.
  - 필터에서 워크스페이스를 하나 고르면 `hdsAllRows.oneWs`가 고정, 나중에, 완료 섹션의 줄에서 워크스페이스 이름을 뺀다. 원본이 "모든 컴퓨터"에 섹션을 추가하면 여기에도 맞춘다.
  - 트리 스타일은 필터 없이 컴퓨터마다 폴더 트리를 보여 준다. `hds_tree.go`의 `hdsTreeMade`가 컴퓨터별 트리를 보관한다.
- 원본 검색(2026-12-28): `yetone/alma`와 `yetone/alma-releases`에서 "all computers", "workspace style", "workspace filter", "sidebar workspace", "all hosts", "remote workspace", "所有电脑", "工作区"를 찾았고 같은 문제를 다룬 이슈와 PR이 없었다.
- 확인: `(cd desktop-native && go test -count=1 ./internal/app -run 'TestHdsAllComputers|TestHdsOneWorkspace')`가 0으로 끝난다.

### 다른 컴퓨터에서 일하는 채팅이 일하는 중으로 보인다

- 목적: herdr-core로 연결된 다른 컴퓨터의 채팅이 일하는 중에 유휴나 빈 셸로 보이지 않는다. 터미널 제목을 끈 Claude는 herdr-core에 상태를 알리지 않으므로 세션 파일의 상태를 쓴다. 윈도우 셸 안에서 일하는 에이전트는 herdr-core가 알린 상태를 버리지 않는다. 원본이 같은 문제를 고치면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치: `server-go/internal/herdr/corestatus.go`의 `inferRemoteClaude`와 `atWorkOnWindows`, `coremachine.go`, `coresessions.go`.
- 원본과의 관계: 원본은 v0.4.3252부터 그 컴퓨터의 Alma에 상태를 물어 화면에 쓴다(`farstate.go`, [docs/far-computers.md](docs/far-computers.md)). 그 컴퓨터에 Alma가 꺼져 있거나 오래됐거나 윈도우이면 묻지 못하므로, 그때는 이 수정이 정한 상태가 보인다.
- 남은 한계: 다른 컴퓨터의 윈도우 셸에서 일을 마친 에이전트는 여전히 셸로 보인다.
- 원본 검색(2026-12-27): 두 저장소에서 "remote idle", "herdr status", "machine idle", "terminal title", "windows shell agent"를 찾았고 같은 문제를 다룬 이슈와 PR이 없었다.
- 확인: `(cd server-go && go test -count=1 ./internal/herdr -run 'TestRemoteClaudeStatus|TestAgentAtWorkInARemoteWindowsShell')`가 0으로 끝난다.

### 한국어 문장이 빠지지 않는다

- 목적: 사용자가 앱을 한국어로 쓴다. 원본은 한국어가 없는 문장을 영어로 보여 주고, 검사도 빠진 한국어를 허용한다. 포크는 빠진 한국어가 있으면 검사가 실패하게 하고, 원본을 합칠 때 원본이 추가한 문장을 모두 번역한다. 용어와 문체는 [docs/translating.md](docs/translating.md)를 따른다. 원본의 검사가 빠진 한국어를 잡게 되면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치:
  - 검사: `desktop-native/internal/i18n/i18n_test.go`의 `TestKoreanIsWhole`이 원본의 `TestKoreanFitsEnglish` 자리에, `android-native/app/src/test/java/me/yetone/alma/support/L10nTest.kt`의 `koreanIsWhole`이 원본의 `koreanKeepsTheSlots` 자리에 있다. iOS의 `ko.lproj/Localizable.strings`는 안드로이드의 `ko.strings`와 같아야 하므로 안드로이드 검사가 함께 확인한다. iOS 데모의 문장은 `L10nTest.kt`의 `koreanIOSDemoIsWhole`이 확인한다.
  - 규칙: `AGENTS.md`와 `docs/translating.md`의 "writes its Korean in the same commit" 문장과, `docs/translating.md`의 "What checks them"에 적힌 검사 설명.
  - 원본에 한국어가 없던 곳: `server-go/internal/bots/bots_locale.go`의 `"ko"`(템플릿으로 만든 봇의 이름, 설명, SOUL)와 `desktop-native/internal/app/qq2006_chrome.go`의 `qq2006SafetyTipsKO`(QQ 2006 테마의 안전 팁), iOS의 `ios-native/Alma/Demo/DemoKorean.swift`(데모의 대화와 카드). `DemoData.swift`의 `t`가 영어 문장을 키로 이 표를 찾고, 값이 끼어드는 문장은 부르는 곳에서 `ko`로 넘긴다.
  - 원본이 번역을 거치지 않던 곳: 안드로이드 `BoardRunsView.kt`의 실행 상태, 시도 상태와 시도 횟수, `BoardsView.kt`의 카드에 있는 유지 횟수.
- 원본을 합친 뒤: 검사가 빠진 키를 알려 주면 그 문장을 번역하고 `sh desktop-native/scripts/sync-locales.sh`를 실행한다. 원본이 언어별 분기(`"zh"`, `"ja"`)를 새로 만들었으면 한국어도 넣는다. 안드로이드의 단어 표에 빠진 한국어는 컴파일 오류로만 드러나고 자동 작업은 안드로이드를 빌드하지 않으므로, 원본을 합친 뒤에는 `./gradlew :app:assembleRelease`까지 돌린다.
- 원본 검색(2026-12-28): `yetone/alma`와 `yetone/alma-releases`에서 "korean template", "bot template language", "bots_locale", "korean fallback", "korean missing"을 찾았고, 한국어를 추가한 [yetone/alma#260](https://github.com/yetone/alma/pull/260) 말고는 관련 이슈와 PR이 없었다.
- 확인: `(cd desktop-native && go test -count=1 ./internal/i18n && go test -count=1 ./internal/app -run Korean) && (cd server-go && go test -count=1 ./internal/bots -run TestLocalizedTemplate) && (cd android-native && ./gradlew :app:testDebugUnitTest --tests '*L10nTest*')`가 0으로 끝난다.

### Legion은 레기온으로 표시한다

- 목적: 한국어 화면에서 Legion 기능의 이름을 "레기온"으로 보여 준다. 원본은 영어 `Legion`을 쓴다. 원본이 "레기온"을 쓰면 원본 코드로 바꾸고 이 항목을 지운다.
- 위치: `shared/locales/ko.json`(사본은 `sync-locales.sh`가 만든다), iOS `ko.lproj`, 안드로이드 `assets/l10n/ko.strings`와 `legion/LegionModels.kt`의 `LegionL`, `docs/translating.md`의 용어집. `desktop-native/internal/app/artifacts_dock.go`의 Legion 탭은 원본이 없는 키 `legion.tab`을 쓰므로 `legion.title`을 쓰게 고쳤다. 명령어 `alma legion`은 그대로다.
- 원본 검색(2026-12-28): `yetone/alma`와 `yetone/alma-releases`에서 "군단", "레기온", "legion korean", "legion name", "번역"을 찾았고 같은 요청을 다룬 이슈와 PR이 없었다.
- 확인: `jq -e '.legion.title=="레기온"' shared/locales/ko.json && (cd desktop-native && go test -count=1 ./internal/i18n)`가 0으로 끝난다.

### Legion 계급을 실제 계급 이름으로 표시한다

- 목적: 한국어 화면에서 Legion의 `Recruit`를 "이병"으로, `Sergeant`를 "병장"으로 보여 준다. 원본의 "신병"은 계급 이름이 아니고, "중사"는 "상병"보다 세 단계 위다.
- 위치: `shared/locales/ko.json`의 `legion.rank`(사본은 `sync-locales.sh`가 만든다)와 `docs/translating.md`의 "Its ranks" 행.
- 원본 검색(2026-12-28): `yetone/alma`와 `yetone/alma-releases`에서 "계급", "병장", "rank", "sergeant"를 찾았고 아래 PR 말고는 관련 이슈와 PR이 없었다.
- 원본 PR: [yetone/alma#540](https://github.com/yetone/alma/pull/540). 원본이 머지하면 다음에 원본을 합칠 때 이 항목을 지운다. 그때까지 포크의 `fix/korean-legion-ranks` 브랜치를 지우지 않는다. PR이 이 브랜치에 있다.
- 확인: `jq -e '.legion.rank | .recruit=="이병" and .sergeant=="병장"' shared/locales/ko.json && (cd desktop-native && go test -count=1 ./internal/i18n)`가 0으로 끝난다.

### 포크 전용 파일

- `AGENTS-fork.md`와 `scripts/fork/`는 원본에 없다. `AGENTS.md`와 `CLAUDE.md`의 둘째 줄이 이 문서를 가리킨다.
- 확인: `timeout 10s grep -c AGENTS-fork.md AGENTS.md CLAUDE.md`가 파일마다 1을 출력한다.
- `scripts/fork/sync.sh`나 `claude-edit.sh`를 고치면 `node --test scripts/fork/sync.test.mjs`를 돌린다. 임시 저장소와 가짜 명령을 쓰므로 실제 push와 설치는 일어나지 않는다.

## 릴리스와 자동 업데이트

- [kargnas/alma-releases](https://github.com/kargnas/alma-releases)의 Release 워크플로가 30분마다 `fork`의 마지막 커밋을 본다. 마지막 릴리스를 만든 커밋과 다르면 맥(Apple Silicon)과 윈도우(x64) 앱을 빌드해 그 저장소의 Releases에 올린다. 원본을 합친 머지도 같은 방식으로 릴리스된다. 빌드나 검사가 하나라도 실패하면 아무것도 게시하지 않는다. 동작, 시크릿, 시험 방법은 그 저장소의 README에 있다.
- 릴리스 번호는 `<package.json의 version>.<n>`이다. 예를 들어 `0.4.3098.2`는 원본 0.4.3098을 바탕으로 한 두 번째 릴리스다. 원본 버전이 올라가면 `0.4.3140.1`처럼 n이 1부터 다시 시작하고, 앱은 이것을 이전 번호보다 높게 비교한다. 그래서 `package.json`의 `version`은 원본 값 그대로 둔다.
- 맥 앱은 개인 팀의 Developer ID로 서명하고 공증한다. 설치된 앱은 같은 팀(`TeamIdentifier`)으로 서명된 업데이트만 받는다(`internal/nupdate/update.go`). 윈도우 앱은 서명하지 않는다.
- `app-update.yml`이 없는 앱(이 방식 이전의 빌드)과 원본 앱은 포크 릴리스로 스스로 바뀌지 않으므로 한 번 직접 바꾼다.
  - 맥: 릴리스의 `alma-<버전>-mac-arm64.zip`을 임시 폴더에 `ditto -x -k`로 풀고, 그 맥에서 `scripts/fork/install-local.sh <임시 폴더>/Alma.app`을 실행한다. 이 스크립트는 `~/backups/alma-fork/`에 최근 백업 3개만 남기므로, 그 폴더에 지켜야 할 백업이 있으면 먼저 옮긴다.
  - 윈도우: 설치된 버전이 릴리스보다 낮은지 먼저 본다. 원본 앱은 스스로 업데이트하므로 포크 릴리스보다 높아져 있을 수 있고, 설치 파일은 버전을 비교하지 않고 덮어쓴다. 설치 파일은 실행 중인 Alma를 끈다.
- 서명 인증서가 끝나기 전에 바꾸는 방법은 `kargnas/alma-releases` README의 "인증서 바꾸기"에 있다.
- Apple Development로 서명한 앱과 Developer ID로 서명한 앱은 팀이 같아서 서로 업데이트할 수 있다. 그러나 macOS가 앱을 알아보는 조건(designated requirement)이 달라서, 둘 사이에서 바뀔 때마다 키체인 창과 화면 기록 같은 권한을 한 번씩 다시 묻는다. Developer ID 릴리스끼리는 다시 묻지 않는다.

## 원본 합치기

운영 맥의 예약 작업이 `~/alma-fork`에서 `scripts/fork/sync.sh`를 실행한다. 이 폴더는 자동 작업 전용이므로 직접 수정하지 않는다. 스크립트는 다음을 차례로 한다.

- 포크의 `main`을 `upstream/main`으로 fast-forward한다.
- 최신 릴리스 태그가 `fork`에 없으면 `~/alma-fork-worktrees/auto-sync`에 임시 worktree를 만들어 병합하고 확인한다. 충돌하거나 확인에 실패하면 아래 "자동 해결"을 한 번 시도한다. 확인을 통과한 커밋만 `fork`에 push하고, 실패하면 `fork`와 설치된 앱을 그대로 둔다.
- 맥 앱에 들어가는 코드가 마지막 빌드와 다르면 새로 빌드한다.
- `scripts/fork/install-local.sh`를 실행한다. 이 스크립트가 아래 "설치 시점"에 따라 앱을 바꾸고 다시 켠다.

로그는 `~/Library/Logs/alma-fork/`에 있다. 안드로이드 앱, 운영 맥이 아닌 맥, 빠진 한국어 문장은 자동으로 처리하지 않는다.

### 자동 해결

- `scripts/fork/claude-edit.sh`가 Claude Code를 비대화형으로 실행한다. Claude Code는 임시 worktree 안의 파일을 읽고 고치며 `git add`와 `git rm`만 할 수 있다. 커밋, push, 테스트 실행, 네트워크는 막혀 있다. 원본이 바꿀 수 있는 `CLAUDE.md`, 설정, hook은 불러오지 않는다. 권한을 늘리지 않는다.
- 결과는 `sync.sh`의 `verify`가 확인한다. 새 충돌 표시가 없고, 릴리스 태그와 이전 `fork`가 모두 조상이고, 포크가 추가한 Go 테스트가 남아 있고, `scripts/fork/`와 이 문서가 그대로이고, `checks`가 통과해야 한다. `checks`는 안드로이드와 iOS 코드를 컴파일하지 않는다.
- 같은 릴리스와 같은 `fork` 커밋은 한 번만 맡긴다. 기록은 `~/.local/state/alma-fork/auto-tried`에 있다. 로그인 만료처럼 코드와 관계없는 이유로 실패했으면 그 줄을 지워 다시 맡긴다.
- 예약 작업의 제한 시간은 60분이다. 확인은 한 번에 10분, Claude Code는 20분으로 제한하므로 빌드에 약 20분이 남는다. 이 값을 늘릴 때는 합계를 다시 계산한다.
- 성공하면 고친 파일이 결과 줄과 병합 커밋의 본문에 남고, 자세한 설명은 `claude-<태그>.log`에 남는다. 다음에 이 저장소에서 작업할 때 그 로그의 확인하지 못한 것과 지울 패치를 처리하고, `git show --remerge-diff <병합 커밋>`으로 고친 내용을 본다.

### 직접 합치기

자동 해결이 실패했거나 사용자가 바로 맞추라고 하면 직접 합친다. `fork`가 바뀌면 자동 작업은 다음 실행에서 이어 간다.

1. `git fetch origin && git fetch --no-tags upstream`을 실행한다. `upstream`이 없으면 `git remote add upstream https://github.com/yetone/alma.git`으로 추가하고 `git remote set-url --push upstream DISABLED`로 push를 막는다.
2. `origin/fork`에서 새 작업 브랜치를 만들고 릴리스 태그의 커밋을 `git merge --no-ff -m "chore: 원본 <태그> 병합"`으로 합친다. 충돌은 원본 수정 위에 포크의 동작을 옮겨 푼다. 충돌을 푼 뒤의 `git commit`은 커밋 훅에서 실패한다. 훅이 원본이 바꾼 TypeScript까지 검사하는데, 원본 코드에 린트 오류가 남아 있기 때문이다. 포크가 고친 파일에 오류가 없는지 확인하고 `HUSKY=0 git commit`으로 끝낸다.
3. 패치별 확인 명령을 실행한다. 원본이 새 문장을 추가했으면 같은 커밋에서 한국어로 번역한다.
4. `.github/workflows/tests.yml`의 검사 명령을 직접 돌린다. 포크에서는 이 워크플로가 실행되지 않을 수 있다. `desktop-native`에서 `go test ./cmd/almapack ./internal/nupdate`도 돌린다. 한꺼번에 돌리면 시간 초과로 실패하는 검사가 있으므로, 실패한 것만 따로 다시 돌린다. 그래도 실패하면 합친 태그를 그대로 체크아웃한 폴더에서 같은 명령을 돌려 비교한다. 원본에서도 실패하는 검사가 있다.
5. `kargnas/alma`의 `fork`로 PR을 연다. 검사가 통과하면 다시 fetch해서 `origin/fork`가 그대로인지 보고, `fork`에서 `git merge --no-ff -m "chore: 원본 <태그> 병합 (#<PR 번호>)" <작업 브랜치>`로 머지하고 push한다.
6. 맥과 윈도우 앱은 `kargnas/alma-releases`가 머지한 `fork`를 릴리스하면 그 릴리스로 스스로 업데이트한다. 안드로이드 앱은 `fork`에서 직접 빌드해 설치한다.

## 맥 앱 빌드와 설치

Apple Silicon 맥, Xcode, Go, pnpm 10, Node 22가 필요하다. Node 26에서는 `better-sqlite3`가 컴파일되지 않는다.

```sh
export PATH="$HOME/.nvm/versions/node/v22.23.4/bin:$PATH" ALMA_SKIP_NOTARIZE=1
export ALMA_MAC_SIGN_IDENTITY="$(security find-identity -v -p codesigning | sed -nE 's/.*"(Apple Development: SANG RAK CHOI [^"]+)".*/\1/p' | head -1)"
: "${ALMA_MAC_SIGN_IDENTITY:?}"
pnpm install --frozen-lockfile
desktop-native/scripts/package.sh -rebuild-server -skip-feed -self-test
scripts/fork/install-local.sh desktop-native/build/package/app/darwin-arm64/Alma.app             # 이 맥. Alma를 껐다 켠다
scripts/fork/install-mac.sh desktop-native/build/package/app/darwin-arm64/Alma.app <ssh 대상>   # 포크 앱이 없는 다른 맥에 처음 설치
```

### 설치 시점

설치는 미루지 않는다. 예약 작업과 에이전트가 직접 하는 설치에 모두 적용하며, `install-local.sh`가 처리한다.

1. 답변 중인 대화가 없고 키보드와 마우스를 10분 동안 쓰지 않았으면 바로 설치한다.
2. 쓰는 중이면 최대 10분 동안 기다리고, 그 사이에 1번을 만족하면 바로 설치한다.
3. 10분이 지나도 쓰는 중이면 그 맥의 화면과 사용자의 폰에 알림을 보내고, 15초 뒤에 Alma를 강제로 끄고 설치한 다음 다시 켠다. 답변 중인 대화가 있어도 설치한다. 정상 종료 신호에 응답하지 않으면 프로세스를 강제로 끝낸다.

사용자가 지금 설치하라고 하면 `--now`를 붙인다. 10분을 기다리지 않으며, 쓰는 중이면 알림을 보내고 15초 뒤에 설치한다. 에이전트가 따로 기다렸다가 실행하거나, 쓰는 중이라는 이유로 설치를 포기하지 않는다. 포크 앱이 이미 있는 다른 맥에는 앱과 `install-local.sh`를 보내 그 맥에서 실행한다.

### 설치 방식

- `~/Documents`처럼 파일 제공자가 관리하는 폴더에서는 빌드하지 않는다. 그 폴더가 앱에 붙이는 확장 속성 때문에 서명이 실패한다.
- `install-local.sh`는 별도 launchd 작업으로 앱을 바꾸므로, Alma 안의 에이전트가 실행해도 된다. 새 앱의 서버가 응답하지 않으면 이전 앱으로 되돌린다. 결과는 `~/Library/Logs/alma-fork/swap.log`에, 이전 앱과 데이터는 `~/backups/alma-fork/<날짜>-<시각>/`에 최근 3개까지 남는다.
- 로컬 빌드는 개인 팀의 Apple Development 인증서로만 서명한다. 회사 인증서는 쓰지 않는다. 같은 인증서로 서명해야 사용자가 허용한 키체인과 권한이 다음 빌드에도 남는다. ad hoc 서명은 빌드할 때마다 다시 묻는다.
- 로컬 빌드에도 업데이트 주소가 들어간다. 설치한 뒤 더 높은 릴리스가 있으면 그 릴리스로 스스로 바뀐다.
- 번들 ID는 원본과 같은 `com.yetone.alma`를 유지한다. 저장된 비밀 값을 여는 키가 키체인에 번들 ID 이름으로 들어 있어, ID를 바꾸면 그 값을 열 수 없다.
- `install-mac.sh`는 서명과 CDHash를 확인하고, Alma가 켜져 있으면 앱을 바꾸지 않고 끝난다. 이전 앱, 적용되지 않은 업데이트, 데이터 폴더는 대상 맥의 `~/backups/alma-<날짜>/`에 둔다. 교체에 실패하면 이전 앱을 되돌린다.
- 앱을 꺼도 켜져 있다고 나오면 Alma의 백그라운드 서버가 돌고 있는 것이다. 사용자에게 확인한 뒤 그 맥에서 `launchctl bootout gui/$(id -u)/com.yetone.alma.server`로 끈다.
- 원본 서명 앱을 포크 앱으로 처음 바꾸면 첫 실행 때 키체인 창이 한 번 뜬다. 사용자가 맥 로그인 암호를 넣고 "항상 허용"을 눌러야 한다. 8초 안에 답하지 않으면 서버가 키 없이 시작하므로 앱을 한 번 껐다 켜야 비밀 값이 열린다.

설치한 맥에서 확인한다. 앞의 두 줄은 빌드한 앱에서 돌린 결과와 같아야 한다.

```sh
codesign --verify --deep --strict /Applications/Alma.app && codesign -dvvv /Applications/Alma.app 2>&1 | grep -E '^(Identifier|CDHash|TeamIdentifier)='
plutil -extract CFBundleShortVersionString raw /Applications/Alma.app/Contents/Info.plist
grep '^url:' /Applications/Alma.app/Contents/Resources/app-update.yml   # kargnas/alma-releases 주소여야 한다
```

되돌릴 때는 Alma를 끄고, 설치한 맥에서 백업한 앱을 제자리에 옮긴다.

```sh
b=~/backups/alma-<날짜>
[ -d "$b/Alma.app.bak" ] && mv /Applications/Alma.app "$b/Alma.app.fork" && mv "$b/Alma.app.bak" /Applications/Alma.app
```

데이터는 새 버전이 저장한 내용이 문제일 때만 되돌린다. 백업한 뒤에 쌓인 대화가 사라지므로 사용자에게 먼저 묻는다. 지금 폴더를 먼저 치우고 복사해야 한다. 그대로 덮어쓰면 남은 데이터베이스 기록이 섞인다.

```sh
d="Library/Application Support/alma"
mv ~/"$d" "$b/alma.after" && cp -cRp "$b/home/$d" ~/"$d"
```

## 안드로이드 앱 빌드와 설치

JDK 21과 Android SDK가 필요하다. JDK 17에서는 `TypingDiffTest`가 실패한다.

```sh
cd android-native
export JAVA_HOME="/Applications/Android Studio.app/Contents/jbr/Contents/Home" ANDROID_HOME="$HOME/Library/Android/sdk"
./gradlew :app:testDebugUnitTest :app:assembleRelease
apk=app/build/outputs/apk/release/app-release.apk
"$ANDROID_HOME/build-tools/36.0.0/aapt2" dump badging "$apk" | grep -E '^(package|application-label):'
"$ANDROID_HOME/build-tools/36.0.0/apksigner" verify --print-certs "$apk" | grep 'certificate DN'   # CN=Alma Fork
adb -s <시리얼> install --user 0 -r "$apk"
```

- 서명 키는 빌드한 맥의 `~/.config/alma-android/`에 있다. 저장소 밖에 있고 그 사용자만 읽을 수 있다. 이 폴더가 없으면 빌드가 debug 키로 서명되고, 그 APK로는 설치된 앱을 업데이트할 수 없다. 새 키를 만들지 말고 먼저 키를 옮겨 온다.
- 원본 앱 `me.yetone.alma`는 지우지 않는다.

폰의 APK가 빌드한 것과 같은지 확인한다. 두 해시가 같아야 한다.

```sh
shasum -a 256 "$apk"
adb -s <시리얼> shell 'sha256sum "$(pm path --user 0 as.kargn.alma | cut -d: -f2)"'
```

설치된 것보다 `versionCode`가 낮은 APK로는 덮어쓸 수 없다. 되돌릴 때는 이전 커밋을 더 높은 `versionCode`로 다시 빌드해 설치한다. 앱을 지우면 페어링이 사라지므로 사용자에게 먼저 묻는다.
