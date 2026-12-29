//! 文件改动的共用形状：commit、status 都用它描述“一个文件怎么变了”。

use serde::Serialize;

use crate::content::{Content, LineStats, line_stats};

#[derive(Debug, Clone, Copy, Serialize)]
#[serde(rename_all = "camelCase")]
pub enum ChangeKind {
    Added,
    Deleted,
    Modified,
    Renamed,
    Copied,
    TypeChanged,
    Conflicted,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct FileChange {
    pub path: String,
    /// 改名或复制的来源路径。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub old_path: Option<String>,
    pub kind: ChangeKind,
    /// 增删行数；任一侧是二进制或过大时为空。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stats: Option<LineStats>,
    /// 任一侧是二进制。
    pub binary: bool,
}

impl FileChange {
    /// 由改动前后两侧的内容生成，同时算出行数与二进制标记。
    pub fn new(path: String, old_path: Option<String>, kind: ChangeKind, before: &Content, after: &Content) -> Self {
        let binary = matches!(before, Content::Binary { .. }) || matches!(after, Content::Binary { .. });
        Self { path, old_path, kind, stats: line_stats(before, after), binary }
    }

    /// 不计算内容的条目（如冲突）。
    pub fn bare(path: String, kind: ChangeKind) -> Self {
        Self { path, old_path: None, kind, stats: None, binary: false }
    }
}
