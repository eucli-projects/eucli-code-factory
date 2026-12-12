//! file：文件改动前后的两份完整内容，由界面计算并渲染 diff。
//!
//! 单个与批量共用同一套取内容的逻辑：批量只是在一次调用里对多个路径重复，
//! 仓库与索引只打开一次，避免每个文件都重新打开仓库。

use anyhow::{Context, Result, bail};
use serde::{Deserialize, Serialize};

use crate::content::Content;
use crate::{path, repo, status};

/// 要看的是哪一种改动。
#[derive(Debug, Clone, Copy, Deserialize)]
#[serde(rename_all = "camelCase")]
pub enum Side {
    /// 某次提交：第一个父提交（根提交为空） → 该提交。
    Commit,
    /// 已暂存：HEAD → 暂存区。
    Staged,
    /// 未暂存：暂存区 → 工作树。
    Unstaged,
}

/// 批量与单个共用的范围参数：看哪一种改动、针对哪个提交或分支。
#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
struct Scope {
    worktree: String,
    side: Side,
    #[serde(default)]
    commit: Option<String>,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct Params {
    worktree: String,
    side: Side,
    /// `side` 为 `commit` 时必填。
    #[serde(default)]
    commit: Option<String>,
    pub path: String,
    /// 改名或复制的来源路径；为空时改动前也取 `path`。
    #[serde(default)]
    old_path: Option<String>,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct BatchParams {
    worktree: String,
    side: Side,
    #[serde(default)]
    commit: Option<String>,
    pub items: Vec<BatchItem>,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct BatchItem {
    pub path: String,
    #[serde(default)]
    pub old_path: Option<String>,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Outcome {
    pub before: Content,
    pub after: Content,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct BatchOutcome {
    pub files: Vec<BatchEntry>,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct BatchEntry {
    pub path: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub before: Option<Content>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub after: Option<Content>,
    /// 这个文件取内容失败的原因；成功时没有此项。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

pub fn run(p: Params) -> Result<Outcome> {
    let scope = Scope { worktree: p.worktree, side: p.side, commit: p.commit };
    let reader = Reader::open(&scope)?;
    let old_path = p.old_path.clone().unwrap_or_else(|| p.path.clone());
    let (before, after) = reader.pair(&p.path, &old_path)?;
    Ok(Outcome { before, after })
}

/// 批量取内容：仓库与索引只打开一次，逐个文件取。
/// 个别文件失败不影响其余：失败原因随该项返回，由调用方决定怎么显示。
pub fn run_batch(p: BatchParams) -> Result<BatchOutcome> {
    let scope = Scope { worktree: p.worktree, side: p.side, commit: p.commit };
    let reader = Reader::open(&scope)?;
    let mut files = Vec::with_capacity(p.items.len());
    for item in p.items {
        let old_path = item.old_path.clone().unwrap_or_else(|| item.path.clone());
        match reader.pair(&item.path, &old_path) {
            Ok((before, after)) => {
                files.push(BatchEntry { path: item.path, before: Some(before), after: Some(after), error: None })
            }
            Err(err) => {
                files.push(BatchEntry { path: item.path, before: None, after: None, error: Some(format!("{err:#}")) })
            }
        }
    }
    Ok(BatchOutcome { files })
}

/// Reader 备好一次调用所需的仓库、索引与基准提交，之后的每个文件都复用它。
struct Reader {
    repo: gix::Repository,
    side: Side,
    /// side 为 commit 时的提交号。
    commit: Option<gix::ObjectId>,
    /// side 为 commit 时的父提交；根提交为 None。
    parent: Option<gix::ObjectId>,
    /// side 为 staged 时的 HEAD；尚无提交为 None。
    head: Option<gix::ObjectId>,
    /// side 为 unstaged 时的工作目录。
    workdir: Option<std::path::PathBuf>,
}

impl Reader {
    fn open(scope: &Scope) -> Result<Self> {
        let repo = repo::open(&scope.worktree)?;
        let mut reader = Reader { repo, side: scope.side, commit: None, parent: None, head: None, workdir: None };
        match scope.side {
            Side::Commit => {
                let raw = scope.commit.as_deref().context("side 为 commit 时必须提供 commit")?;
                let id = repo::parse_id(raw)?;
                let commit = reader.repo.find_commit(id).with_context(|| format!("读取提交 {id} 失败"))?;
                reader.parent = commit.parent_ids().next().map(|p| p.detach());
                reader.commit = Some(id);
            }
            Side::Staged => {
                reader.head = reader.repo.head_id().ok().map(|h| h.detach());
            }
            Side::Unstaged => {
                if scope.commit.is_some() {
                    bail!("side 为 unstaged 时不接受 commit");
                }
                reader.workdir = Some(reader.repo.workdir().context("仓库没有工作树")?.to_path_buf());
            }
        }
        Ok(reader)
    }

    fn pair(&self, path: &str, old_path: &str) -> Result<(Content, Content)> {
        // 单个与批量都经过这里：路径防线只有一处，批量里的非法路径只影响该项。
        let path = path::validate(path)?;
        let old_path = path::validate(old_path)?;
        match self.side {
            Side::Commit => {
                let before = match self.parent {
                    Some(parent) => committed(&self.repo, parent, old_path)?,
                    None => Content::Absent,
                };
                let id = self.commit.expect("side 为 commit 时提交号已解析");
                Ok((before, committed(&self.repo, id, path)?))
            }
            Side::Staged => {
                let index = self.repo.index_or_empty().context("读取暂存区失败")?;
                let before = match self.head {
                    Some(head) => committed(&self.repo, head, old_path)?,
                    None => Content::Absent,
                };
                Ok((before, indexed(&self.repo, &index, path)?))
            }
            Side::Unstaged => {
                let index = self.repo.index_or_empty().context("读取暂存区失败")?;
                let workdir = self.workdir.as_ref().context("仓库没有工作树")?;
                let after = if workdir.join(path).symlink_metadata().is_ok() {
                    status::worktree_content(&self.repo, &index, workdir, path)?
                } else {
                    Content::Absent
                };
                Ok((indexed(&self.repo, &index, old_path)?, after))
            }
        }
    }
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
