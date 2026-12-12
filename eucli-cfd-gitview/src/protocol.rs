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

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;
    use serde_json::json;

    /// 任意 JSON 值：叶子 + 有界递归的数组与对象。
    fn json_value() -> impl Strategy<Value = Value> {
        let leaf = prop_oneof![
            Just(Value::Null),
            any::<bool>().prop_map(Value::Bool),
            any::<i64>().prop_map(|n| Value::Number(n.into())),
            any::<String>().prop_map(Value::String),
        ];
        leaf.prop_recursive(3, 32, 4, |inner| {
            prop_oneof![
                proptest::collection::vec(inner.clone(), 0..4).prop_map(Value::Array),
                proptest::collection::vec(("[A-Za-z0-9_]{1,8}", inner), 0..4)
                    .prop_map(|pairs| Value::Object(pairs.into_iter().collect())),
            ]
        })
    }

    proptest! {
        #![proptest_config(ProptestConfig { failure_persistence: None, ..ProptestConfig::default() })]

        #[test]
        fn property_request_roundtrip(id in any::<u64>(), method in any::<String>(), params in json_value()) {
            let raw = json!({ "id": id, "method": method.clone(), "params": params.clone() });
            let request: Request = serde_json::from_value(raw).expect("完整请求应能反序列化");
            prop_assert_eq!(request.id, id);
            prop_assert_eq!(&request.method, &method);
            prop_assert_eq!(&request.params, &params);

            let without_params: Request =
                serde_json::from_value(json!({ "id": id, "method": method })).expect("params 可省略");
            prop_assert_eq!(without_params.params, Value::Null);
        }

        #[test]
        fn property_arbitrary_text_never_panics(text in any::<String>()) {
            // 任意文本（含中文、Emoji、控制字符与非法 JSON）只允许返回错误。
            let _ = serde_json::from_str::<Request>(&text);
            let _ = serde_json::from_str::<Request>(&format!("{{\"id\":1,\"method\":{text}}}"));
        }

        #[test]
        fn property_response_serializes_exactly_one_side(id in any::<u64>(), value in json_value()) {
            let success = serde_json::to_value(Response::success(id, value.clone())).unwrap();
            prop_assert_eq!(success.get("id"), Some(&json!(id)));
            prop_assert_eq!(success.get("ok"), Some(&json!(true)));
            prop_assert_eq!(success.get("result"), Some(&value));
            prop_assert!(success.get("error").is_none());

            let error = anyhow::anyhow!("失败原因");
            let failure = serde_json::to_value(Response::failure(id, &error)).unwrap();
            prop_assert_eq!(failure.get("ok"), Some(&json!(false)));
            prop_assert!(failure.get("result").is_none());
            prop_assert_eq!(failure.get("error").and_then(Value::as_str), Some("失败原因"));
        }
    }
}
