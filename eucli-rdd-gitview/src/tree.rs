//! tree 与 blob：按指定提交只读列举目录树与读取单文件快照，用于未检出本地分支的文件浏览。
//!
//! 全部直接读 Git 对象库，不检出、不写磁盘；文件大小经对象头预检，超过上限时不读入字节。

use std::cmp::Ordering;

use anyhow::{Context, Result, bail};
use gix::bstr::ByteSlice;
use gix::objs::tree::EntryKind as GixEntryKind;
use serde::{Deserialize, Serialize};

use crate::content::{Content, MAX_BYTES};
use crate::{path, repo};

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct TreeParams {
    pub worktree: String,
    pub commit: String,
    #[serde(default)]
    pub path: String,
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct BlobParams {
    pub worktree: String,
    pub commit: String,
    pub path: String,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub enum EntryKind {
    Dir,
    File,
    Symlink,
    Submodule,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub enum PreviewEntryKind {
    File,
    Symlink,
    Submodule,
    Missing,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct TreeEntry {
    pub name: String,
    pub path: String,
    pub kind: EntryKind,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub size: Option<u64>,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct TreeOutcome {
    pub path: String,
    pub entries: Vec<TreeEntry>,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct BlobOutcome {
    pub path: String,
    pub entry_kind: PreviewEntryKind,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub size: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub link_target: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub submodule_commit: Option<String>,
    pub content: Content,
}

pub fn run_tree(p: TreeParams) -> Result<TreeOutcome> {
    let rel_path = path::validate_optional(&p.path)?;
    let repository = repo::open(&p.worktree)?;
    let commit_id = repo::parse_id(&p.commit)?;
    let root_tree = repository
        .find_commit(commit_id)
        .with_context(|| format!("读取提交 {commit_id} 失败"))?
        .tree()
        .with_context(|| format!("读取提交 {commit_id} 的目录树失败"))?;

    let target_tree = if rel_path.is_empty() {
        root_tree
    } else {
        let entry = root_tree
            .lookup_entry_by_path(rel_path)
            .with_context(|| format!("查找目录 {rel_path:?} 失败"))?
            .with_context(|| format!("目录 {rel_path:?} 不存在"))?;
        if entry.mode().kind() != GixEntryKind::Tree {
            bail!("路径 {rel_path:?} 不是目录");
        }
        entry.object().with_context(|| format!("读取目录 {rel_path:?} 失败"))?.into_tree()
    };

    let mut entries = Vec::new();
    for item in target_tree.iter() {
        let item = item.with_context(|| format!("解码目录 {rel_path:?} 条目失败"))?;
        let name = item.filename().to_str_lossy().into_owned();
        let entry_path = if rel_path.is_empty() { name.clone() } else { format!("{rel_path}/{name}") };
        let (kind, size) = classify_tree_entry(&repository, item.mode().kind(), item.id().detach())?;
        entries.push(TreeEntry { name, path: entry_path, kind, size });
    }
    sort_entries(&mut entries);
    Ok(TreeOutcome { path: rel_path.to_owned(), entries })
}

pub fn run_blob(p: BlobParams) -> Result<BlobOutcome> {
    let rel_path = path::validate(&p.path)?;
    let repository = repo::open(&p.worktree)?;
    let commit_id = repo::parse_id(&p.commit)?;
    let root_tree = repository
        .find_commit(commit_id)
        .with_context(|| format!("读取提交 {commit_id} 失败"))?
        .tree()
        .with_context(|| format!("读取提交 {commit_id} 的目录树失败"))?;

    let Some(entry) =
        root_tree.lookup_entry_by_path(rel_path).with_context(|| format!("查找路径 {rel_path:?} 失败"))?
    else {
        return Ok(BlobOutcome {
            path: rel_path.to_owned(),
            entry_kind: PreviewEntryKind::Missing,
            size: None,
            link_target: None,
            submodule_commit: None,
            content: Content::Absent,
        });
    };

    let oid = entry.id().detach();
    match entry.mode().kind() {
        GixEntryKind::Tree => bail!("路径 {rel_path:?} 是目录，不能作为文件读取"),
        GixEntryKind::Commit => Ok(BlobOutcome {
            path: rel_path.to_owned(),
            entry_kind: PreviewEntryKind::Submodule,
            size: None,
            link_target: None,
            submodule_commit: Some(oid.to_string()),
            content: Content::Absent,
        }),
        GixEntryKind::Link => {
            let target = read_symlink_target(&repository, oid)?;
            Ok(BlobOutcome {
                path: rel_path.to_owned(),
                entry_kind: PreviewEntryKind::Symlink,
                size: None,
                link_target: Some(target),
                submodule_commit: None,
                content: Content::Absent,
            })
        }
        GixEntryKind::Blob | GixEntryKind::BlobExecutable => {
            let header = repository.find_header(oid).with_context(|| format!("读取对象头 {oid} 失败"))?;
            if !header.kind().is_blob() {
                bail!("对象 {oid} 不是文件内容（{:?}）", header.kind());
            }
            let size = header.size();
            let content = if size > MAX_BYTES {
                Content::TooLarge { size }
            } else {
                let object = repository.find_object(oid).with_context(|| format!("读取对象 {oid} 失败"))?;
                Content::classify(object.detach().data)
            };
            Ok(BlobOutcome {
                path: rel_path.to_owned(),
                entry_kind: PreviewEntryKind::File,
                size: Some(size),
                link_target: None,
                submodule_commit: None,
                content,
            })
        }
    }
}

/// Git 快照原始媒体流单文件上限（32 MiB），防止超大二进制在 JSON IPC 管道中耗尽内存。
const MAX_RAW_BLOB_BYTES: u64 = 32 * 1024 * 1024;

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct RawBlobOutcome {
    pub path: String,
    pub size: u64,
    pub base64: String,
}

pub fn run_blob_raw(p: BlobParams) -> Result<RawBlobOutcome> {
    let rel_path = path::validate(&p.path)?;
    let repository = repo::open(&p.worktree)?;
    let commit_id = repo::parse_id(&p.commit)?;
    let root_tree = repository
        .find_commit(commit_id)
        .with_context(|| format!("读取提交 {commit_id} 失败"))?
        .tree()
        .with_context(|| format!("读取提交 {commit_id} 的目录树失败"))?;

    let entry = root_tree
        .lookup_entry_by_path(rel_path)
        .with_context(|| format!("查找路径 {rel_path:?} 失败"))?
        .with_context(|| format!("文件 {rel_path:?} 不存在"))?;

    let oid = entry.id().detach();
    match entry.mode().kind() {
        GixEntryKind::Blob | GixEntryKind::BlobExecutable => {
            let header = repository.find_header(oid).with_context(|| format!("读取对象头 {oid} 失败"))?;
            if !header.kind().is_blob() {
                bail!("对象 {oid} 不是文件内容（{:?}）", header.kind());
            }
            let size = header.size();
            if size > MAX_RAW_BLOB_BYTES {
                bail!("Git 快照文件超过 {} MiB 原始预览上限（实际 {} 字节）", MAX_RAW_BLOB_BYTES >> 20, size);
            }
            let object = repository.find_object(oid).with_context(|| format!("读取对象 {oid} 失败"))?;
            let data = object.detach().data;
            Ok(RawBlobOutcome { path: rel_path.to_owned(), size, base64: encode_base64(&data) })
        }
        GixEntryKind::Tree => bail!("路径 {rel_path:?} 是目录，不能作为文件读取"),
        GixEntryKind::Link => bail!("路径 {rel_path:?} 是符号链接，拒绝跟随读取原始字节"),
        GixEntryKind::Commit => bail!("路径 {rel_path:?} 是子模块引用，不能读取原始字节"),
    }
}

fn encode_base64(input: &[u8]) -> String {
    const TABLE: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    let mut out = String::with_capacity(input.len().div_ceil(3) * 4);
    for chunk in input.chunks(3) {
        let b0 = chunk[0] as u32;
        let b1 = if chunk.len() > 1 { chunk[1] as u32 } else { 0 };
        let b2 = if chunk.len() > 2 { chunk[2] as u32 } else { 0 };
        let triple = (b0 << 16) | (b1 << 8) | b2;
        out.push(TABLE[((triple >> 18) & 0x3f) as usize] as char);
        out.push(TABLE[((triple >> 12) & 0x3f) as usize] as char);
        out.push(if chunk.len() > 1 { TABLE[((triple >> 6) & 0x3f) as usize] as char } else { '=' });
        out.push(if chunk.len() > 2 { TABLE[(triple & 0x3f) as usize] as char } else { '=' });
    }
    out
}

fn classify_tree_entry(
    repository: &gix::Repository,
    mode: GixEntryKind,
    oid: gix::ObjectId,
) -> Result<(EntryKind, Option<u64>)> {
    match mode {
        GixEntryKind::Tree => Ok((EntryKind::Dir, None)),
        GixEntryKind::Link => Ok((EntryKind::Symlink, None)),
        GixEntryKind::Commit => Ok((EntryKind::Submodule, None)),
        GixEntryKind::Blob | GixEntryKind::BlobExecutable => {
            let header = repository.find_header(oid).with_context(|| format!("读取对象头 {oid} 失败"))?;
            Ok((EntryKind::File, Some(header.size())))
        }
    }
}

fn read_symlink_target(repository: &gix::Repository, oid: gix::ObjectId) -> Result<String> {
    let header = repository.find_header(oid).with_context(|| format!("读取符号链接对象头 {oid} 失败"))?;
    if header.size() > MAX_BYTES {
        bail!("符号链接目标过长（{} 字节）", header.size());
    }
    let object = repository.find_object(oid).with_context(|| format!("读取符号链接对象 {oid} 失败"))?;
    Ok(String::from_utf8_lossy(&object.detach().data).into_owned())
}

/// 目录在前，同类条目按不区分大小写的名称排序，重名时以精确字节序收尾保证确定性。
pub fn sort_entries(entries: &mut [TreeEntry]) {
    entries.sort_by(compare_entries);
}

fn kind_rank(kind: EntryKind) -> u8 {
    match kind {
        EntryKind::Dir => 0,
        EntryKind::File => 1,
        EntryKind::Symlink => 2,
        EntryKind::Submodule => 3,
    }
}

fn compare_entries(a: &TreeEntry, b: &TreeEntry) -> Ordering {
    let a_dir = a.kind == EntryKind::Dir;
    let b_dir = b.kind == EntryKind::Dir;
    b_dir
        .cmp(&a_dir)
        .then_with(|| a.name.to_lowercase().cmp(&b.name.to_lowercase()))
        .then_with(|| a.name.cmp(&b.name))
        .then_with(|| kind_rank(a.kind).cmp(&kind_rank(b.kind)))
        .then_with(|| a.path.cmp(&b.path))
        .then_with(|| a.size.cmp(&b.size))
}

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;
    use std::io::Write;
    use std::path::{Path, PathBuf};
    use std::process::{Command, Stdio};
    use std::sync::atomic::{AtomicU64, Ordering as AtomicOrdering};

    struct TempDir(PathBuf);

    impl TempDir {
        fn new(prefix: &str) -> Self {
            static SEQ: AtomicU64 = AtomicU64::new(0);
            let id = SEQ.fetch_add(1, AtomicOrdering::Relaxed);
            let dir = std::env::temp_dir().join(format!("eucli-gitview-{prefix}-{}-{id}", std::process::id()));
            std::fs::create_dir_all(&dir).expect("创建临时目录");
            Self(dir)
        }

        fn path(&self) -> &Path {
            &self.0
        }
    }

    impl Drop for TempDir {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }

    fn git(dir: &Path, args: &[&str]) -> String {
        let out = Command::new("git")
            .current_dir(dir)
            .args(["-c", "core.autocrlf=false", "-c", "user.name=t", "-c", "user.email=t@t"])
            .args(args)
            .output()
            .expect("运行 git");
        assert!(out.status.success(), "git {:?} 失败：{}", args, String::from_utf8_lossy(&out.stderr));
        String::from_utf8_lossy(&out.stdout).trim().to_owned()
    }

    fn hash_object(dir: &Path, data: &[u8]) -> String {
        let mut child = Command::new("git")
            .current_dir(dir)
            .args(["hash-object", "-w", "--stdin"])
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .spawn()
            .expect("启动 git hash-object");
        child.stdin.as_mut().unwrap().write_all(data).expect("写入对象字节");
        let out = child.wait_with_output().expect("等待 git hash-object");
        assert!(out.status.success(), "git hash-object 失败：{}", String::from_utf8_lossy(&out.stderr));
        String::from_utf8_lossy(&out.stdout).trim().to_owned()
    }

    fn build_fixture_repo() -> (TempDir, String) {
        let dir = TempDir::new("tree");
        let root = dir.path();
        git(root, &["init", "-q", "-b", "main"]);

        std::fs::create_dir_all(root.join("src/nested")).unwrap();
        std::fs::create_dir_all(root.join("AlphaDir")).unwrap();
        std::fs::write(root.join("README.md"), b"# Hello\nline2\n").unwrap();
        std::fs::write(root.join("src/main.rs"), b"fn main() {}\n").unwrap();
        std::fs::write(root.join("src/nested/data.bin"), [0x89, b'P', b'N', b'G', 0x00, 0x01]).unwrap();
        std::fs::write(root.join("AlphaDir/note.txt"), b"alpha\n").unwrap();
        git(root, &["add", "."]);

        // 通过索引直接写入符号链接、子模块 gitlink 与超过 2 MiB 的大文件，不依赖平台特权且无需落盘。
        let link_oid = hash_object(root, b"README.md");
        git(root, &["update-index", "--add", "--cacheinfo", &format!("120000,{link_oid},link-readme")]);

        let large_bytes = vec![b'x'; (MAX_BYTES as usize) + 17];
        let large_oid = hash_object(root, &large_bytes);
        git(root, &["update-index", "--add", "--cacheinfo", &format!("100644,{large_oid},huge.txt")]);

        let sub_oid = "1111111111111111111111111111111111111111";
        git(root, &["update-index", "--add", "--cacheinfo", &format!("160000,{sub_oid},deps/submod")]);

        git(root, &["commit", "-q", "-m", "fixture"]);
        let commit = git(root, &["rev-parse", "HEAD"]);
        (dir, commit)
    }

    #[test]
    fn lists_root_and_nested_directories_with_sizes_and_sorting() {
        let (dir, commit) = build_fixture_repo();
        let wt = dir.path().to_string_lossy().into_owned();

        let root = run_tree(TreeParams { worktree: wt.clone(), commit: commit.clone(), path: String::new() }).unwrap();
        assert_eq!(root.path, "");
        let names: Vec<(&str, EntryKind)> = root.entries.iter().map(|e| (e.name.as_str(), e.kind)).collect();
        assert_eq!(
            names,
            vec![
                ("AlphaDir", EntryKind::Dir),
                ("deps", EntryKind::Dir),
                ("src", EntryKind::Dir),
                ("huge.txt", EntryKind::File),
                ("link-readme", EntryKind::Symlink),
                ("README.md", EntryKind::File),
            ]
        );
        let huge = root.entries.iter().find(|e| e.name == "huge.txt").unwrap();
        assert_eq!(huge.size, Some(MAX_BYTES + 17));
        let readme = root.entries.iter().find(|e| e.name == "README.md").unwrap();
        assert_eq!(readme.size, Some(14));
        let link = root.entries.iter().find(|e| e.name == "link-readme").unwrap();
        assert_eq!(link.size, None);

        let src = run_tree(TreeParams { worktree: wt.clone(), commit: commit.clone(), path: "src".into() }).unwrap();
        assert_eq!(src.path, "src");
        assert_eq!(src.entries.len(), 2);
        assert_eq!(src.entries[0].path, "src/nested");
        assert_eq!(src.entries[0].kind, EntryKind::Dir);
        assert_eq!(src.entries[1].path, "src/main.rs");
        assert_eq!(src.entries[1].kind, EntryKind::File);

        let deps = run_tree(TreeParams { worktree: wt, commit, path: "deps".into() }).unwrap();
        assert_eq!(deps.entries.len(), 1);
        assert_eq!(deps.entries[0].kind, EntryKind::Submodule);
        assert_eq!(deps.entries[0].size, None);
    }

    #[test]
    fn reads_text_binary_large_symlink_submodule_and_absent_blobs() {
        let (dir, commit) = build_fixture_repo();
        let wt = dir.path().to_string_lossy().into_owned();

        let text =
            run_blob(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "README.md".into() }).unwrap();
        assert_eq!(text.entry_kind, PreviewEntryKind::File);
        assert_eq!(text.size, Some(14));
        assert!(matches!(text.content, Content::Text { ref text } if text == "# Hello\nline2\n"));

        let bin =
            run_blob(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "src/nested/data.bin".into() })
                .unwrap();
        assert_eq!(bin.entry_kind, PreviewEntryKind::File);
        assert!(matches!(bin.content, Content::Binary { size: 6 }));

        let large =
            run_blob(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "huge.txt".into() }).unwrap();
        assert_eq!(large.entry_kind, PreviewEntryKind::File);
        assert_eq!(large.size, Some(MAX_BYTES + 17));
        assert!(matches!(large.content, Content::TooLarge { size } if size == MAX_BYTES + 17));

        let link =
            run_blob(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "link-readme".into() }).unwrap();
        assert_eq!(link.entry_kind, PreviewEntryKind::Symlink);
        assert_eq!(link.link_target.as_deref(), Some("README.md"));
        assert!(matches!(link.content, Content::Absent));

        let sub =
            run_blob(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "deps/submod".into() }).unwrap();
        assert_eq!(sub.entry_kind, PreviewEntryKind::Submodule);
        assert_eq!(sub.submodule_commit.as_deref(), Some("1111111111111111111111111111111111111111"));
        assert!(matches!(sub.content, Content::Absent));

        let missing =
            run_blob(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "no-such-file.txt".into() })
                .unwrap();
        assert_eq!(missing.entry_kind, PreviewEntryKind::Missing);
        assert!(matches!(missing.content, Content::Absent));

        // 对目录调用 blob、对文件或不存在路径调用 tree、以及越界路径都应明确报错。
        let dir_err =
            run_blob(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "src".into() }).unwrap_err();
        assert!(dir_err.to_string().contains("是目录"), "{dir_err}");

        let file_as_dir =
            run_tree(TreeParams { worktree: wt.clone(), commit: commit.clone(), path: "README.md".into() })
                .unwrap_err();
        assert!(file_as_dir.to_string().contains("不是目录"), "{file_as_dir}");

        let missing_dir =
            run_tree(TreeParams { worktree: wt.clone(), commit: commit.clone(), path: "missing".into() }).unwrap_err();
        assert!(missing_dir.to_string().contains("不存在"), "{missing_dir}");

        assert!(run_tree(TreeParams { worktree: wt.clone(), commit: commit.clone(), path: "../x".into() }).is_err());
        assert!(run_blob(BlobParams { worktree: wt, commit, path: "../x".into() }).is_err());
    }

    #[test]
    fn reads_raw_blob_and_rejects_non_blobs() {
        let (dir, commit) = build_fixture_repo();
        let wt = dir.path().to_string_lossy().into_owned();

        let raw_bin = run_blob_raw(BlobParams {
            worktree: wt.clone(),
            commit: commit.clone(),
            path: "src/nested/data.bin".into(),
        })
        .unwrap();
        assert_eq!(raw_bin.size, 6);
        assert_eq!(raw_bin.base64, "iVBORwAB");
        assert!(run_blob_raw(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "src".into() }).is_err());
        assert!(
            run_blob_raw(BlobParams { worktree: wt.clone(), commit: commit.clone(), path: "link-readme".into() })
                .is_err()
        );
        assert!(run_blob_raw(BlobParams { worktree: wt, commit, path: "deps/submod".into() }).is_err());
    }

    #[test]
    fn encodes_rfc4648_base64_vectors() {
        assert_eq!(encode_base64(b""), "");
        assert_eq!(encode_base64(b"f"), "Zg==");
        assert_eq!(encode_base64(b"fo"), "Zm8=");
        assert_eq!(encode_base64(b"foo"), "Zm9v");
        assert_eq!(encode_base64(b"foobar"), "Zm9vYmFy");
    }

    fn entry_strategy() -> impl Strategy<Value = TreeEntry> {
        let kind = prop_oneof![
            Just(EntryKind::Dir),
            Just(EntryKind::File),
            Just(EntryKind::Symlink),
            Just(EntryKind::Submodule),
        ];
        ("[A-Za-z0-9._-]{1,12}", kind, proptest::option::of(0u64..10000)).prop_map(|(name, kind, size)| TreeEntry {
            path: name.clone(),
            name,
            kind,
            size: if kind == EntryKind::File { size } else { None },
        })
    }

    proptest! {
        #![proptest_config(ProptestConfig { failure_persistence: None, ..ProptestConfig::default() })]

        #[test]
        fn property_tree_sorting_is_deterministic_and_dirs_first(entries in proptest::collection::vec(entry_strategy(), 0..40)) {
            let mut first = entries.clone();
            let mut second = entries;
            second.reverse();
            sort_entries(&mut first);
            sort_entries(&mut second);
            prop_assert_eq!(&first, &second);

            for pair in first.windows(2) {
                let (a, b) = (&pair[0], &pair[1]);
                let a_dir = a.kind == EntryKind::Dir;
                let b_dir = b.kind == EntryKind::Dir;
                if a_dir != b_dir {
                    prop_assert!(a_dir && !b_dir, "目录必须排在非目录之前：{:?} vs {:?}", a, b);
                } else {
                    let ord = a.name.to_lowercase().cmp(&b.name.to_lowercase()).then_with(|| a.name.cmp(&b.name));
                    prop_assert!(ord != Ordering::Greater, "同类条目应按名称升序：{:?} vs {:?}", a, b);
                }
            }
        }
    }
}
