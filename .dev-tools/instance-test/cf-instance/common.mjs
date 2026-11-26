import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

export const EXE_EXT = process.platform === 'win32' ? '.exe' : '';

export function emit(obj, code = 0) {
  process.stdout.write(`${JSON.stringify(obj)}\n`);
  process.exit(code);
}

export function fail(reason) {
  emit({ status: 'failed', reason }, 1);
}

export function requireEnv(name) {
  const val = process.env[name];
  if (!val) {
    fail(`缺少环境变量 ${name}`);
  }
  return val;
}

export function pathsFromEnv() {
  const worktree = requireEnv('EUCLI_CF_WORKTREE');
  const buildDir = requireEnv('EUCLI_CF_BUILD_DIR');
  const dataRoot = requireEnv('EUCLI_CF_DATA_ROOT');
  const toolsDir = requireEnv('EUCLI_CF_TOOLS_DIR');
  const portBase = requireEnv('EUCLI_CF_PORT_BASE');
  return {
    worktree,
    buildDir,
    dataRoot,
    toolsDir,
    depsStore: process.env.EUCLI_CF_DEPS_STORE || '',
    portBase,
    cfdBin: path.join(buildDir, `eucli-cfd${EXE_EXT}`),
    cfBin: path.join(buildDir, `eucli-cf${EXE_EXT}`),
    consoleBin: path.join(buildDir, `eucli-cf-console${EXE_EXT}`),
    cfdDataDir: path.join(dataRoot, 'cfd-data'),
    profilePath: path.join(dataRoot, 'cfd-data', 'service-profile.json'),
    pidPath: path.join(dataRoot, 'eucli-cfd.pid'),
    serverLogPath: path.join(dataRoot, 'eucli-cfd.log'),
  };
}

export function readProfile(profilePath) {
  if (!fs.existsSync(profilePath)) {
    return null;
  }
  const raw = fs.readFileSync(profilePath, 'utf8');
  const doc = JSON.parse(raw);
  if (!doc || typeof doc.port !== 'number' || typeof doc.key !== 'string') {
    throw new Error(`服务画像 ${profilePath} 格式不合法`);
  }
  return doc;
}

export function writeClientConfig(filePath, port, key) {
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
  const content = `server = "http://127.0.0.1:${port}"\nkey = ${JSON.stringify(key)}\n`;
  fs.writeFileSync(filePath, content, { encoding: 'utf8', mode: 0o600 });
}

export function runLogged(tag, cmd, args, opts = {}) {
  process.stderr.write(`[${tag}] > ${cmd} ${args.join(' ')}\n`);
  const res = spawnSync(cmd, args, {
    stdio: ['ignore', 'pipe', 'pipe'],
    encoding: 'utf8',
    windowsHide: true,
    ...opts,
  });
  if (res.stdout) process.stderr.write(res.stdout);
  if (res.stderr) process.stderr.write(res.stderr);
  return res;
}
