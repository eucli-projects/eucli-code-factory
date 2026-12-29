//! commit：一次提交相对第一个父提交改了哪些文件，以及各自的增删行数。

use anyhow::{Context, Result};
use gix::object::tree::diff::ChangeDetached;
use serde::{Deserialize, Serialize};

use crate::change::{ChangeKind, FileChange};
use crate::content::Content;
use crate::repo;

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct Params {
    pub worktree: String,
    pub commit: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Outcome {
    pub id: String,
    pub parents: Vec<String>,
    pub author: String,
    pub email: String,
    pub time: i64,
    /// 完整提交说明。
    pub message: String,
    pub files: Vec<FileChange>,
}

pub fn run(p: Params) -> Result<Outcome> {
    let repo = repo::open(&p.worktree)?;
    let id = repo::parse_id(&p.commit)?;
    let commit = repo.find_commit(id).with_context(|| format!("读取提交 {id} 失败"))?;
    let new_tree = commit.tree()?;
    // 合并提交与 git log 默认一致：对第一个父提交求差异；根提交对空树。
    let old_tree = match commit.parent_ids().next() {
        Some(parent) => repo.find_commit(parent)?.tree()?,
        None => repo.empty_tree(),
    };
    let changes = repo.diff_tree_to_tree(&old_tree, &new_tree, None).context("比较提交前后的文件树失败")?;
    let mut files = Vec::with_capacity(changes.len());
    for change in changes {
        if let Some(file) = file_change(&repo, change)? {
            files.push(file);
        }
    }
    files.sort_by(|a, b| a.path.cmp(&b.path));
    let author = commit.author()?;
    Ok(Outcome {
        id: id.to_string(),
        parents: commit.parent_ids().map(|p| p.to_string()).collect(),
        author: author.name.to_string(),
        email: author.email.to_string(),
        time: author.seconds(),
        message: commit.message_raw()?.to_string(),
        files,
    })
}

/// 把树差异条目转为文件改动；目录与子模块条目不列出。
fn file_change(repo: &gix::Repository, change: ChangeDetached) -> Result<Option<FileChange>> {
    let blob = |id| repo::blob_content(repo, id);
    Ok(Some(match change {
        ChangeDetached::Addition { location, entry_mode, id, .. } => {
            if !entry_mode.is_blob_or_symlink() {
                return Ok(None);
            }
            FileChange::new(location.to_string(), None, ChangeKind::Added, &Content::Absent, &blob(id)?)
        }
        ChangeDetached::Deletion { location, entry_mode, id, .. } => {
            if !entry_mode.is_blob_or_symlink() {
                return Ok(None);
            }
            FileChange::new(location.to_string(), None, ChangeKind::Deleted, &blob(id)?, &Content::Absent)
        }
        ChangeDetached::Modification { location, previous_entry_mode, previous_id, entry_mode, id } => {
            match (previous_entry_mode.is_blob_or_symlink(), entry_mode.is_blob_or_symlink()) {
                (false, false) => return Ok(None),
                (true, true) => {
                    let kind = if previous_entry_mode.kind() == entry_mode.kind() {
                        ChangeKind::Modified
                    } else {
                        ChangeKind::TypeChanged
                    };
                    FileChange::new(location.to_string(), None, kind, &blob(previous_id)?, &blob(id)?)
                }
                (true, false) => FileChange::new(
                    location.to_string(),
                    None,
                    ChangeKind::TypeChanged,
                    &blob(previous_id)?,
                    &Content::Absent,
                ),
                (false, true) => {
                    FileChange::new(location.to_string(), None, ChangeKind::TypeChanged, &Content::Absent, &blob(id)?)
                }
            }
        }
        ChangeDetached::Rewrite {
            source_location,
            source_entry_mode,
            source_id,
            entry_mode,
            id,
            location,
            copy,
            ..
        } => {
            if !source_entry_mode.is_blob_or_symlink() || !entry_mode.is_blob_or_symlink() {
                return Ok(None);
            }
            let kind = if copy { ChangeKind::Copied } else { ChangeKind::Renamed };
            FileChange::new(
                location.to_string(),
                Some(source_location.to_string()),
                kind,
                &blob(source_id)?,
                &blob(id)?,
            )
        }
    }))
}
