//! 与 eucli-cfd 之间的消息形状：标准输入每行一个请求，标准输出每行一个响应。
//!
//! 请求 `{"id":1,"method":"log","params":{...}}`；
//! 响应 `{"id":1,"ok":true,"result":{...}}` 或 `{"id":1,"ok":false,"error":"..."}`。

use serde::{Deserialize, Serialize};
use serde_json::Value;

/// 一条请求。`params` 的形状由 `method` 决定，交给对应查询自行解析。
#[derive(Debug, Deserialize)]
pub struct Request {
    pub id: u64,
    pub method: String,
    #[serde(default)]
    pub params: Value,
}

/// 一条响应。成功时只带 `result`，失败时只带 `error`。
#[derive(Debug, Serialize)]
pub struct Response {
    pub id: u64,
    pub ok: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub result: Option<Value>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

impl Response {
    pub fn success(id: u64, result: Value) -> Self {
        Self { id, ok: true, result: Some(result), error: None }
    }

    pub fn failure(id: u64, error: &anyhow::Error) -> Self {
        Self { id, ok: false, result: None, error: Some(format!("{error:#}")) }
    }
}
