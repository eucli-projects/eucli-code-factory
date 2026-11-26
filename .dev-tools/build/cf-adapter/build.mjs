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
  process.stderr.write(`[build] > ${cmd} ${args.join(' ')}\n`);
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
  const buildDir = requireEnv('EUCLI_CF_BUILD_DIR');
  const depsStore = process.env.EUCLI_CF_DEPS_STORE;

  fs.mkdirSync(buildDir, { recursive: true });

  const goEnv = { ...process.env };
  if (depsStore) {
    goEnv.GOMODCACHE = path.join(depsStore, 'gomod');
  }

  const ext = process.platform === 'win32' ? '.exe' : '';
  const goModuleDir = path.join(worktree, 'eucli-code-factory');
  const targets = [
    { name: `eucli-cfd${ext}`, pkg: './cmd/eucli-cfd' },
    { name: `eucli-cf${ext}`, pkg: './cmd/eucli-cf' },
    { name: `eucli-cf-console${ext}`, pkg: './cmd/eucli-cf-console' },
  ];

  const built = [];
  for (const t of targets) {
    const outPath = path.join(buildDir, t.name);
    run('go', ['-C', goModuleDir, 'build', '-trimpath', '-o', outPath, t.pkg], {
      cwd: worktree,
      env: goEnv,
    });
    built.push(t.name);
  }

  const consoleDist = path.join(buildDir, 'console-dist');
  const pnpmCmd = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm';
  run(
    pnpmCmd,
    [
      '--dir',
      path.join(worktree, 'eucli-cf-console'),
      'exec',
      'vite',
      'build',
      '--outDir',
      consoleDist,
      '--emptyOutDir',
    ],
    {
      cwd: worktree,
      env: process.env,
      shell: process.platform === 'win32',
    },
  );

  emit({ status: 'ok', data: { binaries: built, consoleDist: 'console-dist' } }, 0);
} catch (err) {
  fail(err instanceof Error ? err.message : String(err));
}
