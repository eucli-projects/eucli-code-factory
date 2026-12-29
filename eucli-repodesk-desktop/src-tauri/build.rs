// Tauri 构建脚本。
//
// 开发构建时，把 tauri.conf.dev.json 的内容注入 TAURI_CONFIG，并把其中的 devUrl
// 对齐到启动配置（launch/launch.local.json）里的 devServerPort：
// 窗口的开发地址由这份配置在编译期决定，读不到启动配置时才用配置里的默认值。
//
// 这样多分支并行时，每个分支的窗口都指向自己那份启动配置里的端口，不会都去抢同一个。
use std::path::Path;

fn main() {
    if cfg!(debug_assertions) {
        let config = std::fs::read_to_string("tauri.conf.dev.json")
            .expect("failed to read tauri.conf.dev.json");
        let port = dev_server_port();
        let patched = patch_dev_url(&config, port);
        let inline_config = patched.replace(['\r', '\n'], "");
        std::env::set_var("TAURI_CONFIG", &inline_config);
        println!("cargo:rustc-env=TAURI_CONFIG={inline_config}");
        println!("cargo:rerun-if-changed=../launch/launch.local.json");
        println!("cargo:rerun-if-changed=../launch/launch.example.json");
    }
    tauri_build::build()
}

/// 读启动配置里的 devServerPort；没有这份文件或读不出来时返回 None，表示用配置里的原值。
fn dev_server_port() -> Option<u16> {
    let path = Path::new("../launch/launch.local.json");
    let text = std::fs::read_to_string(path).ok()?;
    let value: serde_json::Value = serde_json::from_str(&text).ok()?;
    let port = value.get("devServerPort")?.as_u64()?;
    u16::try_from(port).ok().filter(|p| *p > 0)
}

/// 把配置里的 devUrl 换成 http://127.0.0.1:<port>，其余内容原样保留。
fn patch_dev_url(config: &str, port: Option<u16>) -> String {
    let Some(port) = port else {
        return config.to_string();
    };
    let value: serde_json::Value = match serde_json::from_str(config) {
        Ok(value) => value,
        Err(_) => return config.to_string(),
    };
    let mut value = value;
    let Some(build) = value.get_mut("build").and_then(|b| b.as_object_mut()) else {
        return config.to_string();
    };
    build.insert(
        "devUrl".into(),
        serde_json::Value::String(format!("http://127.0.0.1:{port}")),
    );
    match serde_json::to_string(&value) {
        Ok(text) => text,
        Err(_) => config.to_string(),
    }
}
