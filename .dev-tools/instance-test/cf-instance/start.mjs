import { spawn } from 'node:child_process';
import fs from 'node:fs';
import { emit, fail, pathsFromEnv, runLogged } from './common.mjs';

try {
  const p = pathsFromEnv();
  if (!fs.existsSync(p.cfdBin)) {
    fail(`找不到构建产物 ${p.cfdBin}`);
  }

  fs.mkdirSync(p.cfdDataDir, { recursive: true });

  const listen = `127.0.0.1:${p.portBase}`;
  if (!fs.existsSync(p.profilePath)) {
    const setupRes = runLogged('start', p.cfdBin, ['setup', '--data', p.cfdDataDir, '--listen', listen], {
      cwd: p.worktree,
    });
    if (setupRes.error) {
      fail(`初始化 eucli-cfd 失败：${setupRes.error.message}`);
    }
    if (setupRes.status !== 0) {
      fail(`初始化 eucli-cfd 失败（退出码 ${setupRes.status}）`);
    }
  }

  const logFd = fs.openSync(p.serverLogPath, 'a');
  const child = spawn(p.cfdBin, ['serve', '--data', p.cfdDataDir], {
    cwd: p.dataRoot,
    detached: true,
    windowsHide: true,
    stdio: ['ignore', logFd, logFd],
  });
  fs.closeSync(logFd);

  if (!child.pid) {
    fail('启动 eucli-cfd 未获得进程 PID');
  }
  child.unref();

  fs.writeFileSync(p.pidPath, `${child.pid}\n`, 'utf8');
  process.stderr.write(`[start] eucli-cfd started pid=${child.pid} listen=${listen}\n`);
  emit({ status: 'ok', data: { pid: child.pid, listen } }, 0);
} catch (err) {
  fail(err instanceof Error ? err.message : String(err));
}
