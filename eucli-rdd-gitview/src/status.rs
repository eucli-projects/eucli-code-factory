//! status：工作树相对 HEAD 的未提交改动，分为已暂存（HEAD 树 → 索引）与未暂存（索引 → 工作树，含未跟踪）。
//!
//! 改名检测关闭：未暂存一侧的改名需要把未跟踪文件逐个与已删除文件比对，代价高且对“看改动”帮助不大。

use std::path::{Path, PathBuf};

use anyhow::{Context, Result, bail};
use gix::bstr::ByteSlice;
use gix::status::index_worktree::iter::Summary;
use serde::{Deserialize, Serialize};

use crate::change::{ChangeKind, FileChange};
use crate::content::Content;
use crate::repo;

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct Params {
    pub worktree: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Outcome {
    /// 当前 HEAD；尚无提交时为空。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub head: Option<String>,
    pub staged: Vec<FileChange>,
    pub unstaged: Vec<FileChange>,
}

pub fn run(p: Params) -> Result<Outcome> {
    let repo = repo::open(&p.worktree)?;
    let workdir = repo.workdir().context("仓库没有工作树")?.to_path_buf();
    let head = repo.head_id().ok().map(|id| id.detach());
    let index = repo.index_or_empty().context("读取暂存区失败")?;
    let iter = repo
        .status(gix::progress::Discard)?
        .index(index.clone().into())
        .tree_index_track_renames(gix::status::tree_index::TrackRenames::Disabled)
        .index_worktree_rewrites(None)
        .index_worktree_submodules(None)
        .untracked_files(gix::status::UntrackedFiles::Files)
        .into_iter(None)
        .context("计算工作区状态失败")?;

    let mut staged = Vec::new();
    let mut unstaged = Vec::new();
    for item in iter {
        match item.context("计算工作区状态失败")? {
            gix::status::Item::TreeIndex(change) => staged.push(staged_change(&repo, change)?),
            gix::status::Item::IndexWorktree(item) => {
                if let Some(change) = unstaged_change(&repo, &index, &workdir, item)? {
                    unstaged.push(change);
                }
            }
        }
    }
    staged.sort_by(|a, b| a.path.cmp(&b.path));
    unstaged.sort_by(|a, b| a.path.cmp(&b.path));
    Ok(Outcome { head: head.map(|h| h.to_string()), staged, unstaged })
}

/// HEAD 树到索引的一条差异。
fn staged_change(repo: &gix::Repository, change: gix::diff::index::Change) -> Result<FileChange> {
    use gix::diff::index::ChangeRef;
    let blob = |id: &gix::oid| repo::blob_content(repo, id.to_owned());
    Ok(match change {
        ChangeRef::Addition { location, id, .. } => {
            FileChange::new(location.to_string(), None, ChangeKind::Added, &Content::Absent, &blob(&id)?)
        }
        ChangeRef::Deletion { location, id, .. } => {
            FileChange::new(location.to_string(), None, ChangeKind::Deleted, &blob(&id)?, &Content::Absent)
        }
        ChangeRef::Modification { location, previous_id, id, .. } => {
            FileChange::new(location.to_string(), None, ChangeKind::Modified, &blob(&previous_id)?, &blob(&id)?)
        }
        ChangeRef::Rewrite { source_location, source_id, location, id, copy, .. } => {
            let kind = if copy { ChangeKind::Copied } else { ChangeKind::Renamed };
            FileChange::new(
                location.to_string(),
                Some(source_location.to_string()),
                kind,
                &blob(&source_id)?,
                &blob(&id)?,
            )
        }
    })
}

/// 索引到工作树的一条差异；无实际变化的条目返回 `None`。
fn unstaged_change(
    repo: &gix::Repository,
    index: &gix::index::State,
    workdir: &Path,
    item: gix::status::index_worktree::Item,
) -> Result<Option<FileChange>> {
    let Some(summary) = item.summary() else { return Ok(None) };
    let path = item.rela_path().to_str_lossy().into_owned();
    let indexed = || -> Result<Content> {
        let entry = index.entry_by_path(item.rela_path()).with_context(|| format!("暂存区中找不到 {path}"))?;
        repo::blob_content(repo, entry.id)
    };
    let on_disk = || worktree_content(repo, index, workdir, &path);
    Ok(Some(match summary {
        Summary::Added => FileChange::new(path.clone(), None, ChangeKind::Added, &Content::Absent, &on_disk()?),
        Summary::Removed => FileChange::new(path.clone(), None, ChangeKind::Deleted, &indexed()?, &Content::Absent),
        Summary::Modified => FileChange::new(path.clone(), None, ChangeKind::Modified, &indexed()?, &on_disk()?),
        Summary::TypeChange => FileChange::new(path.clone(), None, ChangeKind::TypeChanged, &indexed()?, &on_disk()?),
        Summary::Conflict => FileChange::bare(path, ChangeKind::Conflicted),
        Summary::IntentToAdd => FileChange::new(path.clone(), None, ChangeKind::Added, &Content::Absent, &on_disk()?),
        Summary::Renamed | Summary::Copied => bail!("改名检测已关闭，却收到 {path} 的改名条目"),
    }))
}

/// 读取工作树中的文件，并按仓库的过滤规则（如 CRLF 换行转换）转成提交时的形态，
/// 使它与索引中的内容可比。
pub fn worktree_content(
    repo: &gix::Repository,
    index: &gix::index::State,
    workdir: &Path,
    rela: &str,
) -> Result<Content> {
    let full: PathBuf = workdir.join(rela);
    let meta = std::fs::symlink_metadata(&full).with_context(|| format!("读取 {rela} 失败"))?;
    if meta.file_type().is_symlink() {
        let target = std::fs::read_link(&full).with_context(|| format!("读取链接 {rela} 失败"))?;
        return Ok(Content::classify(target.to_string_lossy().replace('\\', "/").into_bytes()));
    }
    if meta.len() > crate::content::MAX_BYTES {
        return Ok(Content::TooLarge { size: meta.len() });
    }
    let raw = std::fs::read(&full).with_context(|| format!("读取 {rela} 失败"))?;
    if crate::content::is_binary(&raw) {
        return Ok(Content::Binary { size: raw.len() as u64 });
    }
    let (mut pipeline, _) = repo.filter_pipeline(None).context("准备过滤规则失败")?;
    let mut converted = Vec::with_capacity(raw.len());
    let mut outcome =
        pipeline.convert_to_git(raw.as_slice(), Path::new(rela), index).with_context(|| format!("转换 {rela} 失败"))?;
    std::io::Read::read_to_end(&mut outcome, &mut converted).with_context(|| format!("转换 {rela} 失败"))?;
    Ok(Content::classify(converted))
}
