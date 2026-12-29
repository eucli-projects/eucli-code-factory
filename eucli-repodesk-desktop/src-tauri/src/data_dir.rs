use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};
use tauri::Manager;

const CONFIG_FILE: &str = "eucli-repodesk-settings.json";
const WRITE_TEST_FILE: &str = ".fw-repodesk-write-test";

#[derive(Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub(crate) struct DataDirStatus {
    pub(crate) data_dir: String,
    pub(crate) default_data_dir: String,
    pub(crate) configured_data_dir: Option<String>,
    pub(crate) writable: bool,
    pub(crate) error: Option<String>,
}

#[derive(Default, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
struct ShellSettings {
    data_dir: Option<String>,
}

pub(crate) fn default_data_dir() -> Result<PathBuf, String> {
    crate::app_layout::default_data_dir()
}

pub(crate) fn resolve_data_dir(app: &tauri::AppHandle) -> Result<PathBuf, String> {
    if let Some(configured) = load_settings(app)?
        .data_dir
        .map(PathBuf::from)
        .filter(|path| !path.as_os_str().is_empty())
    {
        return Ok(configured);
    }
    // 用户在界面里选的优先；没选时用启动配置给的实例根目录；都没有才用程序旁边。
    let launch = crate::launch_config::current();
    let data_dir = launch.instance_root()?;
    if launch.data_dir_override().is_none() {
        let exe_dir = crate::app_layout::current_exe_dir()?;
        crate::legacy_migration::migrate_fastwindow_app_data_if_needed(&exe_dir, &data_dir)?;
    }
    Ok(data_dir)
}

pub(crate) fn data_dir_status(
    app: &tauri::AppHandle,
    runtime_error: Option<String>,
) -> Result<DataDirStatus, String> {
    let settings = load_settings(app)?;
    // 目录来源按优先级：用户在界面里选的 → 启动配置（实例根目录）→ 程序旁边的默认位置。
    let chosen = settings
        .data_dir
        .map(PathBuf::from)
        .filter(|path| !path.as_os_str().is_empty());
    let launch_dir = crate::launch_config::current()
        .data_dir_override()
        .map(Path::to_path_buf);
    let configured = chosen.or(launch_dir);
    let default_data_dir = default_data_dir()?;
    let data_dir = configured
        .clone()
        .unwrap_or_else(|| default_data_dir.clone());
    let writable_result = ensure_writable_dir(&data_dir);
    let writable_error = writable_result.as_ref().err().cloned();
    Ok(DataDirStatus {
        data_dir: data_dir.display().to_string(),
        default_data_dir: default_data_dir.display().to_string(),
        // 这里要展示「实际生效的来源」，启动配置也算配置，否则界面上会显示成默认位置。
        configured_data_dir: configured.map(|path| path.display().to_string()),
        writable: writable_result.is_ok() && runtime_error.is_none(),
        error: runtime_error.or(writable_error),
    })
}

pub(crate) fn save_data_dir(app: &tauri::AppHandle, data_dir: &Path) -> Result<(), String> {
    ensure_writable_dir(data_dir)?;
    let settings = ShellSettings {
        data_dir: Some(data_dir.display().to_string()),
    };
    let config_path = settings_path(app)?;
    if let Some(parent) = config_path.parent() {
        std::fs::create_dir_all(parent).map_err(|e| format!("创建配置目录失败: {e}"))?;
    }
    let payload =
        serde_json::to_string_pretty(&settings).map_err(|e| format!("序列化配置失败: {e}"))?;
    std::fs::write(config_path, format!("{payload}\n"))
        .map_err(|e| format!("保存数据目录配置失败: {e}"))
}

pub(crate) fn ensure_writable_dir(path: &Path) -> Result<(), String> {
    std::fs::create_dir_all(path)
        .map_err(|e| format!("数据目录不可创建: {} ({e})", path.display()))?;
    let test_path = path.join(WRITE_TEST_FILE);
    std::fs::write(&test_path, b"ok")
        .map_err(|e| format!("数据目录不可写: {} ({e})", path.display()))?;
    let _ = std::fs::remove_file(test_path);
    Ok(())
}

fn load_settings(app: &tauri::AppHandle) -> Result<ShellSettings, String> {
    let path = settings_path(app)?;
    let legacy = crate::legacy_migration::legacy_settings_path(&path);
    crate::legacy_migration::migrate_settings_if_needed(&path, legacy.as_deref())?;
    if !path.is_file() {
        return Ok(ShellSettings::default());
    }
    let text = std::fs::read_to_string(&path).map_err(|e| format!("读取数据目录配置失败: {e}"))?;
    serde_json::from_str(&text).map_err(|e| format!("解析数据目录配置失败: {e}"))
}

fn settings_path(app: &tauri::AppHandle) -> Result<PathBuf, String> {
    app.path()
        .app_config_dir()
        .map(|dir| dir.join(CONFIG_FILE))
        .map_err(|e| format!("读取 App 配置目录失败: {e}"))
}
