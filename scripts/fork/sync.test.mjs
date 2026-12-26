// 임시 HOME과 가짜 원격 저장소에서 sync.sh를 그대로 실행한다. 빌드, 서명, 설치, Claude Code는 가짜 명령으로 바꾼다.
// 실행: node --test scripts/fork/sync.test.mjs
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { describe, test } from 'node:test';

const scripts = import.meta.dirname;
const env = { PATH: '/usr/bin:/bin:/usr/sbin:/sbin', GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_NOSYSTEM: '1', LANG: 'en_US.UTF-8' };
const git = (cwd, ...args) => execFileSync('/usr/bin/git', args, { cwd, env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();

function put(root, files, mode = 0o644) {
    for (const [file, text] of Object.entries(files)) {
        mkdirSync(dirname(join(root, file)), { recursive: true });
        writeFileSync(join(root, file), text, { mode });
    }
}

function commit(repo, files, message) {
    put(repo, files);
    git(repo, 'add', '-A');
    git(repo, 'commit', '-q', '-m', message);
    return git(repo, 'rev-parse', 'HEAD');
}

function identify(repo) {
    git(repo, 'config', 'user.name', 'test');
    git(repo, 'config', 'user.email', 'test@example.com');
}

const upstreamFiles = {
    'shared.txt': 'top\nvalue\nbottom\n',
    'AGENTS.md': '# Agents\n',
    'CLAUDE.md': '# Claude\n',
    'desktop-native/go.mod': '',
    'desktop-native/third_party/mygo/go.mod': '',
    'desktop-native/cmd/almapack/main.go': '"feed-url", os.Getenv("ALMA_UPDATE_URL")\n',
    'desktop-native/cmd/almapack/stage.go': 'if p.feedURL != ""\n',
    'server-go/upstream_test.go': 'func TestUpstream(t *testing.T) {}\n',
};

/** 원본에는 새 릴리스 v1.0.1이, 포크에는 자기 수정이 있는 상태를 만든다. */
function setup(t, { release }) {
    const root = mkdtempSync(join(tmpdir(), 'alma-sync-test-'));
    t.after(() => rmSync(root, { recursive: true, force: true }));
    const home = join(root, 'home');
    const checkout = join(home, 'alma-fork');
    const upstream = join(root, 'upstream');
    const origin = join(root, 'origin.git');

    git(root, 'init', '-q', '-b', 'main', upstream);
    identify(upstream);
    commit(upstream, upstreamFiles, 'init');
    git(upstream, 'tag', 'v1.0.0');
    git(root, 'clone', '-q', '--bare', upstream, origin);
    git(root, 'clone', '-q', '-o', 'upstream', upstream, checkout);
    identify(checkout);
    git(checkout, 'remote', 'add', 'origin', origin);
    git(checkout, 'checkout', '-q', '-b', 'fork');

    put(checkout, {
        'scripts/fork/install-local.sh': '#!/bin/bash\necho "$1" >>"$HOME/installed"\n',
        'desktop-native/scripts/package.sh':
            '#!/bin/bash\ncd "$(dirname "$0")/.."\nmkdir -p build/package/app/darwin-arm64/Alma.app\n',
    }, 0o755);
    for (const name of ['sync.sh', 'claude-edit.sh']) copyFileSync(join(scripts, name), join(checkout, 'scripts/fork', name));
    commit(checkout, {
        '.gitignore': 'build/\n',
        'AGENTS-fork.md': '# Fork\n',
        'AGENTS.md': '# Agents\n@AGENTS-fork.md\n',
        'CLAUDE.md': '# Claude\n@AGENTS-fork.md\n',
        'shared.txt': 'top\nfork value\nbottom\n',
        'server-go/fork_test.go': 'func TestForkPatch(t *testing.T) {}\n',
    }, 'fork');
    git(checkout, 'push', '-q', '-u', 'origin', 'fork');
    const before = git(checkout, 'rev-parse', 'HEAD');

    const released = commit(upstream, release, 'release');
    git(upstream, 'tag', 'v1.0.1');

    // sync.sh는 이 폴더를 PATH의 맨 앞에 둔다.
    put(join(home, '.nvm/versions/node/v22.0.0/bin'), {
        node: '#!/bin/bash\n',
        pnpm: '#!/bin/bash\n',
        go: [
            '#!/bin/bash',
            'shared=$(git rev-parse --show-toplevel)/shared.txt',
            'if grep -q BROKEN "$shared"; then echo "FAIL shared"; exit 1; fi',
            'if grep -q SLOW "$shared" && [ ! -e "$HOME/slow" ]; then touch "$HOME/slow"; echo "timed out"; exit 1; fi\n',
        ].join('\n'),
        security: '#!/bin/bash\necho \'  1) 00 "Apple Development: SANG RAK CHOI (TEST)"\'\n',
        codesign: '#!/bin/bash\ncase "$2" in /Applications/*) echo CDHash=old ;; *) echo CDHash=new ;; esac\n',
        plutil: '#!/bin/bash\necho 1.0.1\n',
    }, 0o755);

    const agent = body => put(join(home, '.bun/bin'), { zgap: `#!/bin/bash\npwd -P >>"$HOME/agent-calls"\ncat >"$HOME/prompt"\n${body}\n` }, 0o755);
    agent('echo "the agent must not run"; exit 1');
    const lines = file => (existsSync(join(home, file)) ? readFileSync(join(home, file), 'utf8').trim().split('\n') : []);
    return {
        home, checkout, origin, before, released, agent,
        async run() {
            const child = spawn('/bin/bash', [join(checkout, 'scripts/fork/sync.sh')], { env: { ...env, HOME: home }, stdio: ['ignore', 'pipe', 'pipe'] });
            let output = '';
            for (const stream of [child.stdout, child.stderr]) stream.setEncoding('utf8').on('data', text => { output += text; });
            const [status] = await once(child, 'close');
            return { status, last: output.trim().split('\n').at(-1), output };
        },
        agentCalls: () => lines('agent-calls'),
        prompt: () => readFileSync(join(home, 'prompt'), 'utf8'),
        installs: () => lines('installed').length,
        pushed: () => git(origin, 'rev-parse', 'fork'),
        show: file => git(origin, 'show', `fork:${file}`),
        assertUntouched() {
            assert.equal(git(origin, 'rev-parse', 'fork'), before);
            assert.equal(git(checkout, 'rev-parse', 'HEAD'), before);
            assert.equal(git(checkout, 'status', '--porcelain'), '');
            assert.equal(git(checkout, 'worktree', 'list').split('\n').length, 1);
            assert.equal(lines('installed').length, 0);
        },
    };
}

const conflicting = { 'shared.txt': 'top\nupstream value\nbottom\n' };
const resolve = text => `printf 'top\\n${text}\\nbottom\\n' >shared.txt; git add shared.txt`;

describe('sync.sh', { concurrency: true }, () => {
    test('충돌 없는 릴리스는 Claude Code 없이 합치고 설치한다', async t => {
        const s = setup(t, { release: { 'new.txt': 'new\n' } });
        const { status, last, output } = await s.run();
        assert.equal(status, 0, output);
        assert.equal(last, '설치 시작: 1.0.1');
        assert.equal(git(s.origin, 'rev-parse', 'fork^1', 'fork^2'), `${s.before}\n${s.released}`);
        assert.equal(git(s.checkout, 'rev-parse', 'HEAD'), s.pushed());
        assert.deepEqual(s.agentCalls(), []);
        assert.equal(s.installs(), 1);
    });

    test('충돌을 풀면 확인한 병합 커밋을 push하고 설치하며, 푼 파일을 남긴다', async t => {
        const s = setup(t, { release: conflicting });
        s.agent(resolve('upstream and fork value'));
        const { status, last, output } = await s.run();
        assert.equal(status, 0, output);
        assert.equal(last, '설치 시작: 1.0.1 (자동 해결: shared.txt)');
        assert.equal(git(s.origin, 'rev-parse', 'fork^1', 'fork^2'), `${s.before}\n${s.released}`);
        assert.equal(s.show('shared.txt'), 'top\nupstream and fork value\nbottom');
        assert.match(git(s.origin, 'log', '-1', '--format=%B', 'fork'), /^chore: 원본 v1\.0\.1 병합\n\n.*shared\.txt/);
        assert.equal(git(s.checkout, 'rev-parse', 'HEAD'), s.pushed());
        assert.equal(git(s.checkout, 'worktree', 'list').split('\n').length, 1);
        assert.equal(s.agentCalls().length, 1);
        assert.ok(s.agentCalls()[0].endsWith('/home/alma-fork-worktrees/auto-sync'));
        assert.match(s.prompt(), /MERGE_HEAD는 원본 릴리스다[^]*\nshared\.txt/);
        assert.equal(s.installs(), 1);
    });

    test('같은 릴리스와 같은 fork 커밋은 한 번만 맡기고, fork가 바뀌면 다시 맡긴다', async t => {
        const s = setup(t, { release: conflicting });
        s.agent('echo "판단할 수 없다"');
        const first = await s.run();
        assert.equal(first.status, 2, first.output);
        assert.match(first.last, /^실패: v1\.0\.1 병합 충돌: shared\.txt.*풀지 못했다/);
        s.assertUntouched();

        s.agent(resolve('upstream and fork value'));
        const second = await s.run();
        assert.equal(second.status, 1, second.output);
        assert.match(second.last, /이미 시도했다/);
        assert.equal(s.agentCalls().length, 1);
        s.assertUntouched();

        commit(s.checkout, { 'note.md': 'moved\n' }, 'fork moved');
        git(s.checkout, 'push', '-q', 'origin', 'fork');
        const third = await s.run();
        assert.equal(third.status, 0, third.output);
        assert.equal(s.agentCalls().length, 2);
    });

    const rejected = [
        ['Claude Code가 오류로 끝났다', `${resolve('both')}; exit 1`, /끝내지 못했다/],
        ['충돌 표시가 든 파일을 stage했다', 'git add shared.txt', /충돌 표시가 남았다/],
        ['해결한 코드가 검사에 실패한다', resolve('BROKEN'), /검사가 실패했다/],
        ['포크의 테스트를 지웠다', `${resolve('both')}; git rm -q server-go/fork_test.go`, /테스트가 사라졌다: TestForkPatch/],
        ['포크의 동기화 스크립트를 고쳤다', `${resolve('both')}; echo '#' >>scripts/fork/sync.sh`, /scripts\/fork나 AGENTS-fork\.md가 바뀌었다/],
    ];
    for (const [name, body, reason] of rejected) {
        test(`해결을 거절하면 fork와 설치된 앱이 그대로다: ${name}`, async t => {
            const s = setup(t, { release: conflicting });
            s.agent(body);
            const { status, last, output } = await s.run();
            assert.equal(status, 2, output);
            assert.match(last, reason);
            s.assertUntouched();
        });
    }

    test('한 번만 실패한 검사는 Claude Code에 맡기지 않는다', async t => {
        const s = setup(t, { release: { 'shared.txt': 'top\nvalue\nbottom\nSLOW\n' } });
        const { status, last, output } = await s.run();
        assert.equal(status, 0, output);
        assert.equal(last, '설치 시작: 1.0.1');
        assert.deepEqual(s.agentCalls(), []);
    });

    const broken = { 'shared.txt': 'top\nvalue\nbottom\nBROKEN\n' };

    test('병합 뒤 검사가 실패하면 출력과 함께 맡기고, 고친 결과를 병합 커밋에 담는다', async t => {
        const s = setup(t, { release: broken });
        s.agent(`printf 'top\\nfork value\\nbottom\\nfixed\\n' >shared.txt`);
        const { status, last, output } = await s.run();
        assert.equal(status, 0, output);
        assert.equal(last, '설치 시작: 1.0.1 (자동 해결: shared.txt)');
        assert.match(s.prompt(), /FAIL shared/);
        assert.equal(git(s.origin, 'rev-parse', 'fork^1', 'fork^2'), `${s.before}\n${s.released}`);
        assert.equal(s.show('shared.txt'), 'top\nfork value\nbottom\nfixed');
    });

    test('검사 실패를 고치지 못하면 fork와 설치된 앱이 그대로다', async t => {
        const s = setup(t, { release: broken });
        s.agent('echo "고칠 수 없다"');
        const { status, last, output } = await s.run();
        assert.equal(status, 2, output);
        assert.match(last, /자동 해결 뒤 확인 실패: 검사가 실패했다/);
        s.assertUntouched();
    });

    test('다른 동기화가 실행 중이면 아무것도 하지 않는다', async t => {
        const s = setup(t, { release: { 'new.txt': 'new\n' } });
        mkdirSync(join(s.home, '.local/state/alma-fork'), { recursive: true });
        const holder = spawn('/usr/bin/lockf', ['-k', join(s.home, '.local/state/alma-fork/sync.lock'), '/bin/bash', '-c', 'echo held; read -r _'], { stdio: ['pipe', 'pipe', 'inherit'] });
        await once(holder.stdout, 'data');
        const { status, last } = await s.run();
        holder.stdin.end();
        assert.equal(status, 1);
        assert.equal(last, '실패: 다른 동기화가 실행 중이다');
        s.assertUntouched();
    });
});
