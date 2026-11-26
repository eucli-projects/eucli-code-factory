import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import path from 'node:path';
import { emit, fail, pathsFromEnv } from './common.mjs';

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function isPortOpen(port) {
  return new Promise((resolve) => {
    const socket = net.createConnection({ host: '127.0.0.1', port });
    socket.setTimeout(300);
    socket.once('connect', () => {
      socket.destroy();
      resolve(true);
    });
    socket.once('error', () => {
      socket.destroy();
      resolve(false);
    });
    socket.once('timeout', () => {
      socket.destroy();
      resolve(false);
    });
  });
}

function killPid(pid) {
  if (process.platform === 'win32') {
    spawnSync('taskkill', ['/PID', String(pid), '/T', '/F'], {
      stdio: 'ignore',
      windowsHide: true,
    });
  } else {
    try {
      process.kill(pid, 'SIGTERM');
    } catch {
      // already exited
    }
  }
}

async function main() {
  const p = pathsFromEnv();
  if (!fs.existsSync(p.pidPath)) {
    emit({ status: 'ok' }, 0);
  }

  const raw = fs.readFileSync(p.pidPath, 'utf8').trim();
  const pid = Number.parseInt(raw, 10);
  if (Number.isFinite(pid) && pid > 0) {
    process.stderr.write(`[stop] stopping pid=${pid}\n`);
    killPid(pid);
  }

  const port = Number.parseInt(p.portBase, 10);
  for (let i = 0; i < 100; i += 1) {
    if (!Number.isFinite(port) || !(await isPortOpen(port))) {
      fs.rmSync(p.pidPath, { force: true });
      fs.rmSync(path.join(p.dataRoot, 'health-client.toml'), { force: true });
      emit({ status: 'ok' }, 0);
    }
    await sleep(100);
  }

  fail(`停止实例超时：端口 ${p.portBase} 仍被占用`);
}

main().catch((err) => {
  fail(err instanceof Error ? err.message : String(err));
});
