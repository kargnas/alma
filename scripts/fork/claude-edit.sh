#!/bin/bash
# Claude Code에 worktree 하나의 파일 수정을 맡긴다. 지시문은 표준 입력으로 받고, 답은 표준 출력에 낸다.
# 할 수 있는 일은 worktree 안의 파일 읽기와 수정, git add, git rm, 읽기 전용 명령뿐이다.
# 저장소에 든 설정, hook, 스킬, MCP 서버, CLAUDE.md는 불러오지 않는다. 원본이 바꿀 수 있는 내용이기 때문이다.
set -euo pipefail

usage="usage: scripts/fork/claude-edit.sh <worktree> < prompt"
cd "${1:?$usage}"
# zgap은 bun 스크립트이고 PATH에서 claude를 찾는다. launchd의 PATH에는 둘 다 없다.
export PATH="$HOME/.bun/bin:$HOME/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin"

# zgap의 YOLO 모드가 붙이는 --dangerously-skip-permissions는 disableBypassPermissionsMode가 막는다.
exec timeout -k 30 20m zgap claude -p \
	--settings '{"permissions":{"disableBypassPermissionsMode":"disable"}}' \
	--restricted --safe-mode --strict-mcp-config --no-session-persistence \
	--permission-mode dontAsk --model opus --effort xhigh \
	--tools Read,Grep,Glob,Edit,Bash \
	--allowedTools 'Edit(./**)' 'Bash(git add:*)' 'Bash(git rm:*)'
