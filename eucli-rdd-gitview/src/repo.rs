//! 打开仓库与读取对象的共用部件。

use std::path::Path;

use anyhow::{Context, Result, bail};
use gix::ObjectId;

use crate::content::{Content, MAX_BYTES};

/// 打开工作树所在的仓库。每次查询都重新打开，保证看到的是磁盘上的最新状态。
pub fn open(worktree: &str) -> Result<gix::Repository> {
    let mut repo = gix::open(Path::new(worktree)).with_context(|| format!("打开仓库 {worktree} 失败"))?;
    repo.object_cache_size_if_unset(16 * 1024 * 1024);
    Ok(repo)
}

/// 解析完整提交号。
pub fn parse_id(raw: &str) -> Result<ObjectId> {
    ObjectId::from_hex(raw.as_bytes()).with_context(|| format!("提交号 {raw:?} 不合法"))
}

/// 读取一个 blob 并分类；先看大小，过大的不读入内容。
pub fn blob_content(repo: &gix::Repository, id: ObjectId) -> Result<Content> {
    let header = repo.find_header(id).with_context(|| format!("读取对象 {id} 失败"))?;
    if !header.kind().is_blob() {
        bail!("对象 {id} 不是文件内容（{:?}）", header.kind());
    }
    if header.size() > MAX_BYTES {
        return Ok(Content::TooLarge { size: header.size() });
    }
    let object = repo.find_object(id).with_context(|| format!("读取对象 {id} 失败"))?;
    Ok(Content::classify(object.detach().data))
}

/// 查一个提交的树里某个路径对应的 blob；不存在或不是文件时返回 `None`。
pub fn blob_at(repo: &gix::Repository, commit: ObjectId, path: &str) -> Result<Option<ObjectId>> {
    let tree = repo.find_commit(commit).with_context(|| format!("读取提交 {commit} 失败"))?.tree()?;
    let entry = tree.lookup_entry_by_path(path)?;
    Ok(entry.filter(|e| e.mode().is_blob_or_symlink()).map(|e| e.id().detach()))
}
