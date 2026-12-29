//! log：从若干起点按拓扑顺序列出提交，供界面画提交图。

use anyhow::{Context, Result};
use serde::{Deserialize, Serialize};

use crate::repo;

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct Params {
    /// 仓库内任一工作树的路径；同一仓库的工作树共享提交。
    pub worktree: String,
    /// 起点提交号。
    pub tips: Vec<String>,
    pub skip: usize,
    pub limit: usize,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Commit {
    pub id: String,
    pub parents: Vec<String>,
    pub author: String,
    pub email: String,
    /// 作者时间，Unix 秒。
    pub time: i64,
    pub summary: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Outcome {
    pub commits: Vec<Commit>,
    /// 这一页之后是否还有更早的提交。
    pub has_more: bool,
}

pub fn run(p: Params) -> Result<Outcome> {
    let repo = repo::open(&p.worktree)?;
    let tips = p.tips.iter().map(|t| repo::parse_id(t)).collect::<Result<Vec<_>>>()?;
    let walk = repo.rev_walk(tips).sorting(gix::revision::walk::Sorting::TopoOrder).all().context("遍历提交失败")?;
    let mut commits = Vec::with_capacity(p.limit);
    let mut has_more = false;
    for info in walk.skip(p.skip) {
        let info = info.context("遍历提交失败")?;
        if commits.len() == p.limit {
            has_more = true;
            break;
        }
        let commit = info.object()?;
        let author = commit.author()?;
        commits.push(Commit {
            id: info.id.to_string(),
            parents: commit.parent_ids().map(|id| id.to_string()).collect(),
            author: author.name.to_string(),
            email: author.email.to_string(),
            time: author.seconds(),
            summary: commit.message()?.summary().to_string(),
        });
    }
    Ok(Outcome { commits, has_more })
}
