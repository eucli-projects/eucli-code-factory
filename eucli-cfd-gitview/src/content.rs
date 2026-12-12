//! 文件内容的分类：文本、二进制、过大。统计行数与返回内容都以此为准。

use serde::Serialize;

/// 超过这个大小的文件不读内容、不计行数。
pub const MAX_BYTES: u64 = 2 * 1024 * 1024;

/// 与 git 相同：只看前 8000 字节里有没有 NUL 来判断二进制。
const BINARY_PROBE: usize = 8000;

/// 文件某一侧的内容。
#[derive(Debug, Clone, Serialize)]
#[serde(tag = "kind", rename_all = "camelCase")]
pub enum Content {
    /// 这一侧不存在（新增文件的改动前、删除文件的改动后）。
    Absent,
    Text {
        text: String,
    },
    Binary {
        size: u64,
    },
    TooLarge {
        size: u64,
    },
}

impl Content {
    /// 把读到的字节分类。大小已知超限时应直接用 [`Content::TooLarge`]，不必读入。
    pub fn classify(bytes: Vec<u8>) -> Self {
        let size = bytes.len() as u64;
        if size > MAX_BYTES {
            return Content::TooLarge { size };
        }
        if is_binary(&bytes) {
            return Content::Binary { size };
        }
        match String::from_utf8(bytes) {
            Ok(text) => Content::Text { text },
            Err(err) => Content::Text { text: String::from_utf8_lossy(err.as_bytes()).into_owned() },
        }
    }

    /// 文本内容的字节；不是文本时返回 `None`，不存在时返回空。
    pub fn text_bytes(&self) -> Option<&[u8]> {
        match self {
            Content::Absent => Some(&[]),
            Content::Text { text } => Some(text.as_bytes()),
            Content::Binary { .. } | Content::TooLarge { .. } => None,
        }
    }
}

pub fn is_binary(bytes: &[u8]) -> bool {
    bytes[..bytes.len().min(BINARY_PROBE)].contains(&0)
}

/// 一个文件的增删行数。任一侧不是文本时为 `None`。
#[derive(Debug, Clone, Copy, Serialize)]
pub struct LineStats {
    pub added: u32,
    pub removed: u32,
}

/// 按行计算两份内容之间的增删行数；任一侧不是文本时返回 `None`。
pub fn line_stats(before: &Content, after: &Content) -> Option<LineStats> {
    let (before, after) = (before.text_bytes()?, after.text_bytes()?);
    let input = gix::diff::blob::InternedInput::new(before, after);
    let diff = gix::diff::blob::Diff::compute(gix::diff::blob::Algorithm::Histogram, &input);
    Some(LineStats { added: diff.count_additions(), removed: diff.count_removals() })
}

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;

    #[test]
    fn classifies_text_binary_and_large() {
        assert!(matches!(Content::classify(b"a\nb\n".to_vec()), Content::Text { .. }));
        assert!(matches!(Content::classify(vec![b'a', 0, b'b']), Content::Binary { size: 3 }));
        let large = vec![b'a'; (MAX_BYTES + 1) as usize];
        assert!(matches!(Content::classify(large), Content::TooLarge { .. }));
    }

    #[test]
    fn counts_lines() {
        let before = Content::classify(b"a\nb\nc\n".to_vec());
        let after = Content::classify(b"a\nB\nc\nd\n".to_vec());
        let stats = line_stats(&before, &after).unwrap();
        assert_eq!((stats.added, stats.removed), (2, 1));
        let added = line_stats(&Content::Absent, &after).unwrap();
        assert_eq!((added.added, added.removed), (4, 0));
        assert!(line_stats(&Content::Binary { size: 1 }, &after).is_none());
    }

    /// 大小分类的阈值语料：普通大小、恰好 2 MiB、超过 2 MiB。
    fn sizes() -> impl Strategy<Value = usize> {
        prop_oneof![0..9000usize, Just(MAX_BYTES as usize), Just(MAX_BYTES as usize + 1)]
    }

    fn ascii_bytes(size: usize, nul_at: Option<usize>) -> Vec<u8> {
        let mut bytes = vec![b'a'; size];
        if let Some(index) = nul_at
            && index < size
        {
            bytes[index] = 0;
        }
        bytes
    }

    proptest! {
        #![proptest_config(ProptestConfig { failure_persistence: None, cases: 64, ..ProptestConfig::default() })]

        #[test]
        fn property_classify_precedence_and_size(
            size in sizes(),
            nul_at in proptest::option::of(0usize..9000),
        ) {
            let bytes = ascii_bytes(size, nul_at);
            let size = bytes.len() as u64;
            let binary = bytes[..bytes.len().min(BINARY_PROBE)].contains(&0);
            match Content::classify(bytes) {
                Content::TooLarge { size: got } => {
                    prop_assert!(size > MAX_BYTES);
                    prop_assert_eq!(got, size);
                }
                Content::Binary { size: got } => {
                    prop_assert!(size <= MAX_BYTES);
                    prop_assert!(binary);
                    prop_assert_eq!(got, size);
                }
                Content::Text { text } => {
                    prop_assert!(size <= MAX_BYTES);
                    prop_assert!(!binary);
                    prop_assert_eq!(text.len() as u64, size);
                }
                Content::Absent => prop_assert!(false, "classify 不应返回 Absent"),
            }
        }

        #[test]
        fn property_arbitrary_bytes_never_lose_binary_probe(bytes in proptest::collection::vec(any::<u8>(), 0..9000)) {
            let binary = bytes[..bytes.len().min(BINARY_PROBE)].contains(&0);
            match Content::classify(bytes.clone()) {
                Content::Binary { size } => {
                    prop_assert!(binary);
                    prop_assert_eq!(size, bytes.len() as u64);
                    let classified = Content::classify(bytes);
                    prop_assert_eq!(classified.text_bytes(), None);
                }
                Content::Text { text } => {
                    prop_assert!(!binary);
                    let lossy = String::from_utf8_lossy(&bytes).into_owned();
                    prop_assert_eq!(text.as_bytes(), lossy.as_bytes());
                }
                Content::TooLarge { .. } => prop_assert!(bytes.len() as u64 > MAX_BYTES),
                Content::Absent => prop_assert!(false, "classify 不应返回 Absent"),
            }
        }

        #[test]
        fn property_line_stats_bounds(
            before_lines in proptest::collection::vec("[A-Za-z0-9 ]{0,20}", 0..40),
            after_lines in proptest::collection::vec("[A-Za-z0-9 ]{0,20}", 0..40),
            crlf in any::<bool>(),
        ) {
            let newline = if crlf { "\r\n" } else { "\n" };
            let before = Content::classify(before_lines.join(newline).into_bytes());
            let after = Content::classify(after_lines.join(newline).into_bytes());
            let stats = line_stats(&before, &after).expect("两侧都是文本时应能计算行数");
            prop_assert!(stats.added as usize <= after_lines.len());
            prop_assert!(stats.removed as usize <= before_lines.len());
            let identical = line_stats(&before, &before).expect("同一内容应能计算行数");
            prop_assert_eq!((identical.added, identical.removed), (0, 0));
        }

        #[test]
        fn property_appending_a_line_adds_one(
            lines in proptest::collection::vec("[A-Za-z0-9 ]{1,20}", 0..30),
            extra in "[A-Za-z0-9 ]{1,20}",
            crlf in any::<bool>(),
        ) {
            let newline = if crlf { "\r\n" } else { "\n" };
            let mut after_lines = lines.clone();
            after_lines.push(extra);
            let before = Content::classify(lines.join(newline).into_bytes());
            let after = Content::classify(after_lines.join(newline).into_bytes());
            let stats = line_stats(&before, &after).expect("两侧都是文本时应能计算行数");
            // 追加一行可能因末尾换行状态让旧最后一行也计入增删，但净增行数必须恰好为 1。
            prop_assert_eq!(stats.added as i64 - stats.removed as i64, 1);
            prop_assert!(stats.added >= 1);
            prop_assert!(stats.removed <= 1);
        }
    }
}
