//! file：一个文件改动前、改动后的两份完整内容，由界面计算并渲染 diff。

use anyhow::{Context, Result, bail};
use serde::{Deserialize, Serialize};

use crate::content::Content;
use crate::{repo, status};

/// 要看的是哪一种改动。
#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
pub enum Side {
    /// 某次提交：第一个父提交（根提交为空） → 该提交。
    Commit,
    /// 已暂存：HEAD → 暂存区。
    Staged,
    /// 未暂存：暂存区 → 工作树。
    Unstaged,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct Params {
    pub worktree: String,
    pub side: Side,
    /// `side` 为 `commit` 时必填。
    #[serde(default)]
    pub commit: Option<String>,
    pub path: String,
    /// 改名或复制的来源路径；为空时改动前也取 `path`。
    #[serde(default)]
    pub old_path: Option<String>,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Outcome {
    pub before: Content,
    pub after: Content,
}

pub fn run(p: Params) -> Result<Outcome> {
    let repo = repo::open(&p.worktree)?;
    let old_path = p.old_path.as_deref().unwrap_or(&p.path);
    let (before, after) = match p.side {
        Side::Commit => {
            let raw = p.commit.as_deref().context("side 为 commit 时必须提供 commit")?;
            let id = repo::parse_id(raw)?;
            let commit = repo.find_commit(id).with_context(|| format!("读取提交 {id} 失败"))?;
            let before = match commit.parent_ids().next() {
                Some(parent) => committed(&repo, parent.detach(), old_path)?,
                None => Content::Absent,
            };
            (before, committed(&repo, id, &p.path)?)
        }
        Side::Staged => {
            let index = repo.index_or_empty().context("读取暂存区失败")?;
            let before = match repo.head_id() {
                Ok(head) => committed(&repo, head.detach(), old_path)?,
                Err(_) => Content::Absent,
            };
            (before, indexed(&repo, &index, &p.path)?)
        }
        Side::Unstaged => {
            if p.commit.is_some() {
                bail!("side 为 unstaged 时不接受 commit");
            }
            let index = repo.index_or_empty().context("读取暂存区失败")?;
            let workdir = repo.workdir().context("仓库没有工作树")?.to_path_buf();
            let after = if workdir.join(&p.path).symlink_metadata().is_ok() {
                status::worktree_content(&repo, &index, &workdir, &p.path)?
            } else {
                Content::Absent
            };
            (indexed(&repo, &index, old_path)?, after)
        }
    };
    Ok(Outcome { before, after })
}

fn committed(repo: &gix::Repository, commit: gix::ObjectId, path: &str) -> Result<Content> {
    match repo::blob_at(repo, commit, path)? {
        Some(id) => repo::blob_content(repo, id),
        None => Ok(Content::Absent),
    }
}

fn indexed(repo: &gix::Repository, index: &gix::index::State, path: &str) -> Result<Content> {
    match index.entry_by_path(path.into()) {
        Some(entry) => repo::blob_content(repo, entry.id),
        None => Ok(Content::Absent),
    }
}
