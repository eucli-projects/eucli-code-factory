import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

function emit(obj, code = 0) {
  process.stdout.write(`${JSON.stringify(obj)}\n`);
  process.exit(code);
}

function fail(reason) {
  emit({ status: 'failed', reason }, 1);
}

function requireEnv(name) {
  const val = process.env[name];
  if (!val) {
    fail(`缺少环境变量 ${name}`);
  }
  return val;
}

function run(cmd, args, opts = {}) {
  process.stderr.write(`[deps] > ${cmd} ${args.join(' ')}\n`);
  const res = spawnSync(cmd, args, {
    stdio: ['ignore', 'pipe', 'pipe'],
    encoding: 'utf8',
    windowsHide: true,
    ...opts,
  });
  if (res.stdout) process.stderr.write(res.stdout);
  if (res.stderr) process.stderr.write(res.stderr);
  if (res.error) {
    fail(`执行 ${cmd} 失败：${res.error.message}`);
  }
  if (res.status !== 0) {
    fail(`${cmd} ${args.join(' ')} 退出码 ${res.status}`);
  }
}

try {
  const worktree = requireEnv('EUCLI_CF_WORKTREE');
  const depsDir = requireEnv('EUCLI_CF_DEPS_DIR');
  const depsStore = requireEnv('EUCLI_CF_DEPS_STORE');

  const goModCache = path.join(depsStore, 'gomod');
  const pnpmStore = path.join(depsStore, 'pnpm');

  fs.mkdirSync(depsDir, { recursive: true });
  fs.mkdirSync(goModCache, { recursive: true });
  fs.mkdirSync(pnpmStore, { recursive: true });

  const goEnv = { ...process.env, GOMODCACHE: goModCache };
  run('go', ['-C', path.join(worktree, 'eucli-code-factory'), 'mod', 'download'], {
    cwd: worktree,
    env: goEnv,
  });

  const pnpmCmd = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm';
  run(
    pnpmCmd,
    ['--dir', path.join(worktree, 'eucli-cf-console'), 'install', '--frozen-lockfile', '--store-dir', pnpmStore],
    {
      cwd: worktree,
      env: process.env,
      shell: process.platform === 'win32',
    },
  );

  emit({ status: 'ok' }, 0);
} catch (err) {
  fail(err instanceof Error ? err.message : String(err));
}
