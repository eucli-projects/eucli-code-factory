import fs from 'node:fs';
import path from 'node:path';
import { emit, fail, pathsFromEnv, readProfile, runLogged, writeClientConfig } from './common.mjs';

function mustPass(tag, cmd, args, opts) {
  const res = runLogged(tag, cmd, args, opts);
  if (res.error) {
    fail(`${tag} 执行失败：${res.error.message}`);
  }
  if (res.status !== 0) {
    fail(`${tag} 失败（退出码 ${res.status}）`);
  }
}

try {
  const p = pathsFromEnv();

  // 1. 校验正式构建产物齐全
  for (const bin of [p.cfdBin, p.cfBin, p.consoleBin]) {
    if (!fs.existsSync(bin)) {
      fail(`缺少正式构建产物：${bin}`);
    }
  }
  const consoleIndex = path.join(p.buildDir, 'console-dist', 'index.html');
  if (!fs.existsSync(consoleIndex)) {
    fail(`缺少控制台前端构建产物：${consoleIndex}`);
  }

  // 2. 冒烟验证运行中的隔离 eucli-cfd 实例
  const profile = readProfile(p.profilePath);
  if (!profile) {
    fail(`找不到运行中实例的服务画像：${p.profilePath}`);
  }
  const clientCfg = path.join(p.toolsDir, 'verify-client.toml');
  writeClientConfig(clientCfg, profile.port, profile.key);
  mustPass('smoke-ping', p.cfBin, ['--config', clientCfg, 'ping'], { cwd: p.worktree });
  mustPass('smoke-spaces', p.cfBin, ['--config', clientCfg, 'space', 'list'], { cwd: p.worktree });

  // 3. Go 静态检查与单元测试（-short 跳过重型的端到端测试，由关键阶段显式执行全量）
  const goEnv = { ...process.env };
  if (p.depsStore) {
    goEnv.GOMODCACHE = path.join(p.depsStore, 'gomod');
  }
  const goModuleDir = path.join(p.worktree, 'eucli-code-factory');
  mustPass('go-vet', 'go', ['-C', goModuleDir, 'vet', './...'], { cwd: p.worktree, env: goEnv });
  mustPass('go-test', 'go', ['-C', goModuleDir, 'test', '-short', './...'], { cwd: p.worktree, env: goEnv });

  // 4. 发布工具测试
  const releaseToolDir = path.join(p.worktree, '.dev-tools', 'release', 'eucli-cfd');
  mustPass('release-tool-test', 'go', ['-C', releaseToolDir, 'test', './...'], { cwd: p.worktree, env: goEnv });

  // 5. 控制台前端类型校验与单测
  const pnpmCmd = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm';
  mustPass('console-test', pnpmCmd, ['--dir', path.join(p.worktree, 'eucli-cf-console'), 'test'], {
    cwd: p.worktree,
    env: process.env,
    shell: process.platform === 'win32',
  });

  emit({ status: 'ok' }, 0);
} catch (err) {
  fail(err instanceof Error ? err.message : String(err));
}
