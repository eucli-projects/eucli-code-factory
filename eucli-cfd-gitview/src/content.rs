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
}
