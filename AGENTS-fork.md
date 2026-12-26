# AGENTS-fork.md

`kargnas/alma`는 `yetone/alma`의 개인 포크다. 사용자는 코딩하지 않는다. 원본 합치기, 수정, 빌드, 설치는 모두 에이전트가 한다. 코드 규칙은 원본의 [CLAUDE.md](CLAUDE.md)를 따른다. 이 문서와 다르면 이 문서가 우선한다.

## 운영 기준

- 운영 브랜치: main
- 받는 대상: upstream/main
- 마지막 반영: upstream/main `26a72e414bb5347cacf07f1f4fe355d90bf7a263` (맥 0.4.3080, 안드로이드 10.47)
- PR 머지 방식: merge commit
- push 담당: 한 번에 한 기기의 한 스레드

## 하지 않는 것

- CLAUDE.md의 "Releasing"은 원본 관리자용이다. 포크에서는 `version`을 올리지 않고 태그와 릴리스를 만들지 않는다. `v*` 태그를 push하면 `release.yml`이 원본의 릴리스 저장소에 배포를 요청한다.
- 원본 저장소에는 PR, 이슈, 댓글을 올리지 않는다. `gh`는 기본으로 원본을 고르므로 항상 `--repo kargnas/alma`를 붙인다.
- 이 저장소는 공개다. 커밋 이메일은 계정의 GitHub `noreply` 주소를 쓴다. 기기 이름, 내부 주소, 폰 정보, 키의 값은 커밋과 문서에 적지 않는다.
- GitHub 웹이나 API로 머지하면 계정의 공개 이메일이 머지 커밋에 남는다. 머지 커밋은 로컬에서 만들어 push한다.
- 포크만의 변경은 설치와 유지에 필요한 것으로 한정한다.

## 원본과 다른 부분

원본을 합칠 때마다 아래 확인 명령을 저장소 맨 위에서 모두 실행한다.

### 맥 앱은 스스로 업데이트하지 않는다

- 목적: 원본 배포판이 포크 앱을 덮어쓰지 않게 한다.
- 위치: `desktop-native/cmd/almapack/main.go`의 `-feed-url`에 기본값이 없다. 주소가 없으면 `stage.go`가 `app-update.yml`을 만들지 않고, `internal/app/pkgupd_updater.go`가 업데이트 확인과 설치를 모두 거절한다.
- 원본 검색(2026-12-26): `yetone/alma`와 `yetone/alma-releases`에서 "disable auto update", "fork build update feed", "app-update.yml"을 찾았고 관련 이슈와 PR이 없었다.
- 확인: `timeout 10s grep -Fq '"feed-url", os.Getenv("ALMA_UPDATE_URL")' desktop-native/cmd/almapack/main.go && timeout 10s grep -Fq 'if p.feedURL != ""' desktop-native/cmd/almapack/stage.go`가 0으로 끝난다.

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

### 한국어로 볼 수 있다

- 목적: 사용자가 앱을 한국어로 쓴다. 용어와 문체는 [docs/translating.md](docs/translating.md)를 따른다.
- 위치: 데스크톱과 웹 UI는 `shared/locales/ko.json`, iOS는 `ko.lproj`, 안드로이드는 `assets/l10n/ko*.strings`와 `res/values-ko`에 문장이 있다. 코드 안에 있는 단어 표, 날짜, 글꼴, 줄바꿈(`third_party/mygo/internal/text/lang.go`의 `keepHangulWords`), 서버의 알림 문구도 한국어를 함께 다룬다.
- 원본을 합친 뒤: 원본이 추가한 문장은 한국어가 없으므로 아래 검사가 빠진 키를 알려 준다. 그 문장을 번역하고 `sh desktop-native/scripts/sync-locales.sh`를 실행한다. 원본이 언어별 분기(`"zh"`, `"ja"`)를 새로 만들었으면 한국어도 넣는다.
- 원본 PR: [yetone/alma#260](https://github.com/yetone/alma/pull/260). 원본이 머지하면 다음에 원본을 합칠 때 이 항목을 지운다. 그때까지 포크의 `feat/korean-ui`와 `assets/korean-ui` 브랜치를 지우지 않는다. PR과 그 그림이 이 브랜치에 있다.
- 확인: `(cd desktop-native && go test ./internal/i18n && go test ./internal/app -run Korean) && (cd android-native && ./gradlew :app:testDebugUnitTest --tests '*L10nTest*')`가 0으로 끝난다.

### 포크 전용 파일

- `AGENTS-fork.md`와 `scripts/fork/`는 원본에 없다. `AGENTS.md`와 `CLAUDE.md`의 둘째 줄이 이 문서를 가리킨다.
- 확인: `timeout 10s grep -c AGENTS-fork.md AGENTS.md CLAUDE.md`가 파일마다 1을 출력한다.

## 원본 합치기

1. `git fetch origin && git fetch --no-tags upstream`을 실행한다. `upstream`이 없으면 `git remote add upstream https://github.com/yetone/alma.git`으로 추가하고 `git remote set-url --push upstream DISABLED`로 push를 막는다.
2. `origin/main`에서 새 작업 브랜치를 만들고 `git merge --no-ff upstream/main`을 실행한다. 충돌은 원본 수정 위에 포크의 동작을 옮겨 푼다. 충돌을 푼 뒤의 `git commit`은 커밋 훅에서 실패한다. 훅이 원본이 바꾼 TypeScript까지 검사하는데, 원본 코드에 린트 오류가 남아 있기 때문이다. 포크가 고친 파일에 오류가 없는지 확인하고 `HUSKY=0 git commit`으로 끝낸다.
3. "마지막 반영"의 SHA와 버전을 고치고, 패치별 확인 명령을 실행한다.
4. `.github/workflows/tests.yml`의 검사 명령을 직접 돌린다. 포크에서는 이 워크플로가 실행되지 않을 수 있다. `desktop-native`에서 `go test ./cmd/almapack ./internal/nupdate`도 돌린다.
5. `kargnas/alma`의 `main`으로 PR을 연다. 검사가 통과하면 `main`에서 `git merge --no-ff <작업 브랜치>`로 머지하고 push한다.
6. `main`에서 맥 앱과 안드로이드 앱을 빌드해 설치한다.

## 맥 앱 빌드와 설치

Apple Silicon 맥, Xcode, Go, pnpm 10, Node 22가 필요하다. Node 26에서는 `better-sqlite3`가 컴파일되지 않는다.

```sh
export PATH="$HOME/.nvm/versions/node/v22.23.4/bin:$PATH" ALMA_SKIP_NOTARIZE=1
export ALMA_MAC_SIGN_IDENTITY="$(security find-identity -v -p codesigning | sed -nE 's/.*"(Apple Development: [^"]+)".*/\1/p' | head -1)"
: "${ALMA_MAC_SIGN_IDENTITY:?}"
pnpm install --frozen-lockfile
desktop-native/scripts/package.sh -rebuild-server -skip-feed -self-test
scripts/fork/install-mac.sh desktop-native/build/package/app/darwin-arm64/Alma.app <ssh 대상>
```

- 개인 팀의 Apple Development 인증서로만 서명한다. 회사 인증서는 쓰지 않는다. 같은 인증서로 서명해야 사용자가 허용한 키체인과 권한이 다음 빌드에도 남는다. ad hoc 서명은 빌드할 때마다 다시 묻는다.
- 번들 ID는 원본과 같은 `com.yetone.alma`를 유지한다. 저장된 비밀 값을 여는 키가 키체인에 번들 ID 이름으로 들어 있어, ID를 바꾸면 그 값을 열 수 없다.
- 설치 스크립트는 서명과 CDHash를 확인하고, Alma가 켜져 있으면 앱을 바꾸지 않고 끝난다. 이전 앱, 적용되지 않은 업데이트, 데이터 폴더는 대상 맥의 `~/backups/alma-<날짜>/`에 둔다. 교체에 실패하면 이전 앱을 되돌린다.
- 앱을 꺼도 켜져 있다고 나오면 Alma의 백그라운드 서버가 돌고 있는 것이다. 사용자에게 확인한 뒤 그 맥에서 `launchctl bootout gui/$(id -u)/com.yetone.alma.server`로 끈다.
- 원본 서명 앱을 포크 앱으로 처음 바꾸면 첫 실행 때 키체인 창이 한 번 뜬다. 사용자가 맥 로그인 암호를 넣고 "항상 허용"을 눌러야 한다. 8초 안에 답하지 않으면 서버가 키 없이 시작하므로 앱을 한 번 껐다 켜야 비밀 값이 열린다.

설치한 맥에서 확인한다. 앞의 두 줄은 빌드한 앱에서 돌린 결과와 같아야 한다.

```sh
codesign --verify --deep --strict /Applications/Alma.app && codesign -dvvv /Applications/Alma.app 2>&1 | grep -E '^(Identifier|CDHash|TeamIdentifier)='
plutil -extract CFBundleShortVersionString raw /Applications/Alma.app/Contents/Info.plist
ls /Applications/Alma.app/Contents/Resources/app-update.yml   # 없어야 한다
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
