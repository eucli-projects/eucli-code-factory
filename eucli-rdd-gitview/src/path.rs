//! 仓库内相对路径的防线：文件查询只接受以 `/` 分隔、不含空段与 `.` / `..` 的相对路径，
//! 避免把界面传来的路径拼进工作树时逃出仓库。

use anyhow::{Result, bail};

/// 校验并返回仓库内非空相对路径。拒绝空路径、NUL、绝对路径、盘符/冒号、反斜杠与 `.` / `..` 段。
pub fn validate(raw: &str) -> Result<&str> {
    if raw.is_empty() {
        bail!("文件路径不能为空");
    }
    if raw.contains('\0') || raw.contains('\\') || raw.starts_with('/') || raw.contains(':') {
        bail!("文件路径 {raw:?} 不合法：应为以 / 分隔的仓库内相对路径");
    }
    for seg in raw.split('/') {
        if seg.is_empty() || seg == "." || seg == ".." {
            bail!("文件路径 {raw:?} 不合法：含有空段、. 或 ..");
        }
    }
    Ok(raw)
}

/// 校验可选的目录相对路径：空字符串表示仓库根目录，非空时遵循与 [`validate`] 相同的规则。
pub fn validate_optional(raw: &str) -> Result<&str> {
    if raw.is_empty() {
        return Ok("");
    }
    validate(raw)
}

#[cfg(test)]
mod tests {
    use super::*;
    use proptest::prelude::*;

    #[test]
    fn rejects_traversal_and_absolute_paths() {
        for bad in ["", "../x", "a/../../b", "a/./b", "/abs", "C:/abs", "a\\b", "a//b", "a/", ".", "..", "a\0b"] {
            assert!(validate(bad).is_err(), "{bad:?} 应被拒绝");
        }
        for good in ["a", "a/b", "dir/文件.txt", "a b/c-d_e.f"] {
            assert_eq!(validate(good).unwrap(), good);
            assert_eq!(validate_optional(good).unwrap(), good);
        }
        assert_eq!(validate_optional("").unwrap(), "");
        assert!(validate_optional("../x").is_err());
    }

    proptest! {
        #![proptest_config(ProptestConfig { failure_persistence: None, ..ProptestConfig::default() })]

        #[test]
        fn property_matches_reference_rules(raw in any::<String>()) {
            let expected = !raw.is_empty()
                && !raw.contains('\0')
                && !raw.contains('\\')
                && !raw.starts_with('/')
                && !raw.contains(':')
                && raw.split('/').all(|seg| !seg.is_empty() && seg != "." && seg != "..");
            prop_assert_eq!(validate(&raw).is_ok(), expected, "路径 {:?}", raw);
            if expected {
                prop_assert_eq!(validate(&raw).unwrap(), raw.as_str());
            }
            let expected_opt = raw.is_empty() || expected;
            prop_assert_eq!(validate_optional(&raw).is_ok(), expected_opt, "目录路径 {:?}", raw);
        }

        #[test]
        fn property_safe_segments_are_accepted(segments in proptest::collection::vec("[A-Za-z0-9._-]{1,16}", 1..6)) {
            let expected = segments.iter().all(|seg| seg != "." && seg != "..");
            let raw = segments.join("/");
            prop_assert_eq!(validate(&raw).is_ok(), expected, "路径 {:?}", raw);
        }
    }
}
