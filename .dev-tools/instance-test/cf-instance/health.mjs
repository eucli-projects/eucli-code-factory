import fs from 'node:fs';
import path from 'node:path';
import { emit, fail, pathsFromEnv, readProfile, runLogged, writeClientConfig } from './common.mjs';

try {
  const p = pathsFromEnv();
  if (!fs.existsSync(p.cfBin)) {
    fail(`找不到构建产物 ${p.cfBin}`);
  }
  const profile = readProfile(p.profilePath);
  if (!profile) {
    fail(`服务画像尚未生成：${p.profilePath}`);
  }

  const cfgPath = path.join(p.dataRoot, 'health-client.toml');
  writeClientConfig(cfgPath, profile.port, profile.key);

  const res = runLogged('health', p.cfBin, ['--config', cfgPath, 'ping'], {
    cwd: p.worktree,
    timeout: 5000,
  });
  if (res.error) {
    fail(`健康检查失败：${res.error.message}`);
  }
  if (res.status !== 0) {
    fail(`实例尚未就绪（ping 退出码 ${res.status}）`);
  }
  emit({ status: 'ok' }, 0);
} catch (err) {
  fail(err instanceof Error ? err.message : String(err));
}
