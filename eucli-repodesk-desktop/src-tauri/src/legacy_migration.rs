//! 旧版 eucli-code-factory-console 本地数据的非破坏性兼容迁移。
//!
//! 仅在全新默认布局尚未初始化时，从旧版同级路径复制配置与服务端数据，
//! 保留旧版文件不动，绝不干扰显式 --dataDir / launch.local.json 隔离实例。

use std::fs;
use std::path::{Path, PathBuf};

pub(crate) const LEGACY_APP_DIR_NAME: &str = "eucli-code-factory-console";
pub(crate) const CURRENT_APP_DIR_NAME: &str = "eucli-repodesk";
pub(crate) const LEGACY_SETTINGS_FILE: &str = "eucli-code-factory-console-settings.json";

#[cfg(debug_assertions)]
pub(crate) const LEGACY_DESKTOP_IDENTIFIER: &str = "com.fastwindow.euclicodefactoryconsole.dev";
#[cfg(not(debug_assertions))]
pub(crate) const LEGACY_DESKTOP_IDENTIFIER: &str = "com.fastwindow.euclicodefactoryconsole";

pub(crate) fn legacy_settings_path(current_settings_path: &Path) -> Option<PathBuf> {
    let config_dir = current_settings_path.parent()?;
    let roaming_root = config_dir.parent()?;
    Some(
        roaming_root
            .join(LEGACY_DESKTOP_IDENTIFIER)
            .join(LEGACY_SETTINGS_FILE),
    )
}

/// 当新版数据目录配置文件尚不存在时，非破坏性地从旧版标识目录复制过来。
/// 若旧版文件已损坏则快速失败，绝不静默丢弃用户配置。
pub(crate) fn migrate_settings_if_needed(
    current_path: &Path,
    legacy_path: Option<&Path>,
) -> Result<bool, String> {
    if current_path.is_file() {
        return Ok(false);
    }
    let Some(legacy) = legacy_path else {
        return Ok(false);
    };
    if !legacy.is_file() {
        return Ok(false);
    }
    let text = fs::read_to_string(legacy)
        .map_err(|e| format!("读取旧版数据目录配置 {} 失败: {e}", legacy.display()))?;
    serde_json::from_str::<serde_json::Value>(&text)
        .map_err(|e| format!("解析旧版数据目录配置 {} 失败: {e}", legacy.display()))?;
    write_file_atomic(current_path, text.as_bytes())?;
    Ok(true)
}

/// 仅在标准 FastWindow 商店安装布局（`<apps>/eucli-repodesk/package` → `<apps>/eucli-repodesk/data`）
/// 且目标数据目录为空时，非破坏性地复制同级旧版应用目录中的连接配置与服务端数据，跳过 webview2 缓存。
pub(crate) fn migrate_fastwindow_app_data_if_needed(
    exe_dir: &Path,
    target_data_dir: &Path,
) -> Result<bool, String> {
    let Some(legacy_data_dir) = resolve_legacy_fastwindow_data_dir(exe_dir, target_data_dir) else {
        return Ok(false);
    };
    if is_app_data_initialized(target_data_dir) || !is_app_data_initialized(&legacy_data_dir) {
        return Ok(false);
    }
    fs::create_dir_all(target_data_dir)
        .map_err(|e| format!("创建目标数据目录 {} 失败: {e}", target_data_dir.display()))?;

    let mut copied_any = false;
    let legacy_conn = legacy_data_dir.join("connection.toml");
    let target_conn = target_data_dir.join("connection.toml");
    if legacy_conn.is_file() && !target_conn.exists() {
        copy_file_atomic(&legacy_conn, &target_conn)?;
        copied_any = true;
    }

    let legacy_server = legacy_data_dir.join("server");
    let target_server = target_data_dir.join("server");
    if legacy_server.is_dir() {
        copied_any |= copy_dir_non_destructive(&legacy_server, &target_server)?;
    }
    Ok(copied_any)
}

fn resolve_legacy_fastwindow_data_dir(exe_dir: &Path, target_data_dir: &Path) -> Option<PathBuf> {
    let exe_name = exe_dir.file_name()?.to_str()?;
    if !exe_name.eq_ignore_ascii_case("package") {
        return None;
    }
    let app_container = exe_dir.parent()?;
    let app_name = app_container.file_name()?.to_str()?;
    if !app_name.eq_ignore_ascii_case(CURRENT_APP_DIR_NAME) {
        return None;
    }
    if target_data_dir != app_container.join("data") {
        return None;
    }
    let apps_root = app_container.parent()?;
    Some(apps_root.join(LEGACY_APP_DIR_NAME).join("data"))
}

fn is_app_data_initialized(data_dir: &Path) -> bool {
    data_dir.join("connection.toml").is_file()
        || data_dir.join("server").join("spaces.json").is_file()
}

fn copy_dir_non_destructive(src_dir: &Path, dst_dir: &Path) -> Result<bool, String> {
    fs::create_dir_all(dst_dir)
        .map_err(|e| format!("创建迁移目录 {} 失败: {e}", dst_dir.display()))?;
    let mut copied_any = false;
    let entries = fs::read_dir(src_dir)
        .map_err(|e| format!("读取旧版数据目录 {} 失败: {e}", src_dir.display()))?;
    for entry in entries {
        let entry =
            entry.map_err(|e| format!("遍历旧版数据目录 {} 失败: {e}", src_dir.display()))?;
        let file_type = entry
            .file_type()
            .map_err(|e| format!("读取文件类型 {} 失败: {e}", entry.path().display()))?;
        let name = entry.file_name();
        if is_transient_filename(&name) {
            continue;
        }
        let src_path = entry.path();
        let dst_path = dst_dir.join(&name);
        if file_type.is_dir() {
            copied_any |= copy_dir_non_destructive(&src_path, &dst_path)?;
        } else if file_type.is_file() && !dst_path.exists() {
            copy_file_atomic(&src_path, &dst_path)?;
            copied_any = true;
        }
    }
    Ok(copied_any)
}

fn is_transient_filename(name: &std::ffi::OsStr) -> bool {
    name.to_str()
        .is_some_and(|s| s.ends_with(".tmp") || s.starts_with(".fw-"))
}

fn copy_file_atomic(src: &Path, dst: &Path) -> Result<(), String> {
    let bytes =
        fs::read(src).map_err(|e| format!("读取旧版数据文件 {} 失败: {e}", src.display()))?;
    write_file_atomic(dst, &bytes)
}

fn write_file_atomic(dst: &Path, bytes: &[u8]) -> Result<(), String> {
    if let Some(parent) = dst.parent() {
        fs::create_dir_all(parent)
            .map_err(|e| format!("创建目标目录 {} 失败: {e}", parent.display()))?;
    }
    let tmp = dst.with_extension(format!(
        "{}.migrate-tmp",
        dst.extension().and_then(|s| s.to_str()).unwrap_or("dat")
    ));
    fs::write(&tmp, bytes).map_err(|e| format!("写入临时迁移文件 {} 失败: {e}", tmp.display()))?;
    if let Err(err) = fs::rename(&tmp, dst) {
        let _ = fs::remove_file(&tmp);
        return Err(format!("落盘迁移文件 {} 失败: {err}", dst.display()));
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::time::{SystemTime, UNIX_EPOCH};

    fn unique_temp_dir(tag: &str) -> PathBuf {
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .expect("system clock")
            .as_nanos();
        let dir = std::env::temp_dir().join(format!(
            "eucli-repodesk-migration-{tag}-{}-{nanos}",
            std::process::id()
        ));
        fs::create_dir_all(&dir).expect("create temp dir");
        dir
    }

    #[test]
    fn migrates_legacy_settings_and_preserves_source() {
        let root = unique_temp_dir("settings");
        let legacy = root
            .join(LEGACY_DESKTOP_IDENTIFIER)
            .join(LEGACY_SETTINGS_FILE);
        let current = root
            .join("com.fastwindow.euclirepodesk")
            .join("eucli-repodesk-settings.json");
        fs::create_dir_all(legacy.parent().unwrap()).unwrap();
        fs::write(&legacy, "{\n  \"dataDir\": \"C:\\\\custom\\\\data\"\n}\n").unwrap();

        let migrated = migrate_settings_if_needed(&current, Some(&legacy)).unwrap();
        assert!(migrated, "expected settings migration to run");
        assert!(current.is_file(), "expected new settings file to exist");
        assert!(legacy.is_file(), "expected legacy settings file to remain");
        assert_eq!(
            fs::read_to_string(&current).unwrap(),
            fs::read_to_string(&legacy).unwrap()
        );

        let second = migrate_settings_if_needed(&current, Some(&legacy)).unwrap();
        assert!(!second, "second call must be idempotent");
        let _ = fs::remove_dir_all(&root);
    }

    #[test]
    fn rejects_corrupted_legacy_settings_without_creating_current() {
        let root = unique_temp_dir("settings-bad");
        let legacy = root
            .join(LEGACY_DESKTOP_IDENTIFIER)
            .join(LEGACY_SETTINGS_FILE);
        let current = root
            .join("com.fastwindow.euclirepodesk")
            .join("eucli-repodesk-settings.json");
        fs::create_dir_all(legacy.parent().unwrap()).unwrap();
        fs::write(&legacy, "{not-valid-json").unwrap();

        assert!(migrate_settings_if_needed(&current, Some(&legacy)).is_err());
        assert!(!current.exists());
        let _ = fs::remove_dir_all(&root);
    }

    #[test]
    fn migrates_sibling_fastwindow_app_data_and_skips_webview2() {
        let apps_root = unique_temp_dir("fw-apps");
        let legacy_data = apps_root.join(LEGACY_APP_DIR_NAME).join("data");
        let legacy_server = legacy_data.join("server");
        let legacy_backups = legacy_server.join("backups").join("v2-to-v3");
        let legacy_webview = legacy_data.join("webview2");
        fs::create_dir_all(&legacy_backups).unwrap();
        fs::create_dir_all(&legacy_webview).unwrap();
        fs::write(legacy_data.join("connection.toml"), "mode = 'builtin'\n").unwrap();
        fs::write(legacy_server.join("server.toml"), "format = 3\n").unwrap();
        fs::write(
            legacy_server.join("spaces.json"),
            "[{\"id\":\"a\",\"root\":\"/repo\"}]\n",
        )
        .unwrap();
        fs::write(
            legacy_server.join("service-profile.json"),
            "{\"port\":9371,\"key\":\"abc\"}\n",
        )
        .unwrap();
        fs::write(legacy_backups.join("server.toml"), "format = 2\n").unwrap();
        fs::write(legacy_webview.join("Cache"), "ignore-me").unwrap();

        let new_app = apps_root.join(CURRENT_APP_DIR_NAME);
        let new_exe_dir = new_app.join("package");
        let new_data = new_app.join("data");
        fs::create_dir_all(&new_exe_dir).unwrap();

        let migrated = migrate_fastwindow_app_data_if_needed(&new_exe_dir, &new_data).unwrap();
        assert!(migrated, "expected sibling app data migration");
        assert_eq!(
            fs::read_to_string(new_data.join("connection.toml")).unwrap(),
            "mode = 'builtin'\n"
        );
        assert!(new_data.join("server").join("spaces.json").is_file());
        assert!(new_data.join("server").join("server.toml").is_file());
        assert!(new_data
            .join("server")
            .join("service-profile.json")
            .is_file());
        assert!(new_data
            .join("server")
            .join("backups")
            .join("v2-to-v3")
            .join("server.toml")
            .is_file());
        assert!(
            !new_data.join("webview2").exists(),
            "webview2 cache must not be copied"
        );
        assert!(
            legacy_server.join("spaces.json").is_file(),
            "legacy files must stay intact"
        );

        let second = migrate_fastwindow_app_data_if_needed(&new_exe_dir, &new_data).unwrap();
        assert!(!second, "second run must not re-migrate");
        let _ = fs::remove_dir_all(&apps_root);
    }

    #[test]
    fn skips_app_data_migration_for_custom_data_dir_or_non_fastwindow_layout() {
        let apps_root = unique_temp_dir("fw-skip");
        let legacy_data = apps_root.join(LEGACY_APP_DIR_NAME).join("data");
        fs::create_dir_all(&legacy_data).unwrap();
        fs::write(legacy_data.join("connection.toml"), "mode = 'builtin'\n").unwrap();

        let new_exe_dir = apps_root.join(CURRENT_APP_DIR_NAME).join("package");
        let custom_data = apps_root.join("isolated-override-data");
        fs::create_dir_all(&new_exe_dir).unwrap();

        assert!(!migrate_fastwindow_app_data_if_needed(&new_exe_dir, &custom_data).unwrap());
        assert!(!custom_data.join("connection.toml").exists());

        let dist_exe_dir = apps_root.join("v5-windows").join("package");
        let dist_data = apps_root.join("v5-windows").join("data");
        fs::create_dir_all(&dist_exe_dir).unwrap();
        assert!(!migrate_fastwindow_app_data_if_needed(&dist_exe_dir, &dist_data).unwrap());
        assert!(!dist_data.join("connection.toml").exists());
        let _ = fs::remove_dir_all(&apps_root);
    }
}
