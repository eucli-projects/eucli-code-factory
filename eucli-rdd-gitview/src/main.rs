//! eucli-rdd-gitview：eucli-rdd 的只读 Git 视图子进程。
//!
//! 标准输入每行一个 JSON 请求，标准输出每行一个 JSON 响应（以 id 对应，可乱序）；
//! 每个请求在独立线程中处理，互不阻塞。标准输入关闭时退出。只读取仓库，从不写入。

mod change;
mod commit;
mod content;
mod file;
mod log;
mod path;
mod protocol;
mod repo;
mod status;
mod tree;

use std::io::{BufRead, Write};
use std::sync::{Arc, Mutex};

use anyhow::{Context, Result, bail};
use serde::de::DeserializeOwned;
use serde_json::Value;

use protocol::{Request, Response};

fn main() -> Result<()> {
    if std::env::args().nth(1).as_deref() == Some("version") {
        println!("{}", serde_json::json!({ "version": env!("CARGO_PKG_VERSION") }));
        return Ok(());
    }
    let stdout = Arc::new(Mutex::new(std::io::stdout()));
    let mut workers = Vec::new();
    for line in std::io::stdin().lock().lines() {
        let line = line.context("读取标准输入失败")?;
        if line.trim().is_empty() {
            continue;
        }
        let request: Request = serde_json::from_str(&line).with_context(|| format!("请求不是合法 JSON：{line}"))?;
        let stdout = Arc::clone(&stdout);
        workers.push(std::thread::spawn(move || {
            let response = match dispatch(&request.method, request.params) {
                Ok(result) => Response::success(request.id, result),
                Err(err) => Response::failure(request.id, &err),
            };
            write(&stdout, &response);
        }));
        workers.retain(|w| !w.is_finished());
    }
    for worker in workers {
        let _ = worker.join();
    }
    Ok(())
}

fn dispatch(method: &str, params: Value) -> Result<Value> {
    match method {
        "log" => to_value(log::run(parse(params)?)?),
        "commit" => to_value(commit::run(parse(params)?)?),
        "status" => to_value(status::run(parse(params)?)?),
        "file" => to_value(file::run(parse(params)?)?),
        "files" => to_value(file::run_batch(parse(params)?)?),
        "tree" => to_value(tree::run_tree(parse(params)?)?),
        "blob" => to_value(tree::run_blob(parse(params)?)?),
        "blob_raw" => to_value(tree::run_blob_raw(parse(params)?)?),
        other => bail!("未知方法 {other:?}"),
    }
}

fn parse<T: DeserializeOwned>(params: Value) -> Result<T> {
    serde_json::from_value(params).context("参数不合法")
}

fn to_value(v: impl serde::Serialize) -> Result<Value> {
    serde_json::to_value(v).context("编码结果失败")
}

/// 一次写出完整的一行；标准输出断开说明父进程已退出，此时只能静默结束。
fn write(stdout: &Mutex<std::io::Stdout>, response: &Response) {
    let mut line = match serde_json::to_vec(response) {
        Ok(line) => line,
        Err(err) => serde_json::to_vec(&Response::failure(response.id, &err.into())).expect("错误响应总能编码"),
    };
    line.push(b'\n');
    let mut out = stdout.lock().expect("标准输出锁不会中毒：持锁期间不 panic");
    let _ = out.write_all(&line).and_then(|()| out.flush());
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rejects_unknown_method() {
        let err = dispatch("nope", Value::Null).unwrap_err();
        assert!(err.to_string().contains("未知方法"), "{err}");
    }

    #[test]
    fn rejects_missing_and_unknown_params() {
        // 缺参数：worktree 是四个查询的共同必填项。
        let err = dispatch("status", serde_json::json!({})).unwrap_err();
        assert!(format!("{err:#}").contains("参数不合法"), "{err:#}");
        // 多参数：deny_unknown_fields 让拼错的字段立刻暴露，而不是被静默忽略。
        let err = dispatch("status", serde_json::json!({"worktree": "x", "extra": 1})).unwrap_err();
        assert!(format!("{err:#}").contains("参数不合法"), "{err:#}");
    }

    #[test]
    fn rejects_unknown_side() {
        let err = dispatch(
            "file",
            serde_json::json!({
                "worktree": "x", "side": "nope", "path": "a.txt"
            }),
        )
        .unwrap_err();
        assert!(format!("{err:#}").contains("参数不合法"), "{err:#}");
    }

    #[test]
    fn reports_unreadable_repository() {
        let err = dispatch("status", serde_json::json!({"worktree": "no/such/dir"})).unwrap_err();
        assert!(format!("{err:#}").contains("打开仓库"), "{err:#}");
    }
}
