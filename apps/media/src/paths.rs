use std::path::{Component, Path, PathBuf};

#[derive(Debug, PartialEq, Eq)]
pub enum PathError {
    Escapes,
    Empty,
    Absolute,
}

impl std::fmt::Display for PathError {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            PathError::Escapes => write!(formatter, "path escapes its root"),
            PathError::Empty => write!(formatter, "path is empty"),
            PathError::Absolute => write!(formatter, "path is absolute"),
        }
    }
}

impl std::error::Error for PathError {}

/// Resolves a stored media path under `root`, refusing anything that would
/// leave it. The database stores web paths such as `/assets/img/x.jpg`, so a
/// single leading slash is stripped; everything else must be a plain relative
/// path. Traversal, Windows drive prefixes and UNC roots are all rejected.
pub fn resolve_under(root: &Path, stored: &str) -> Result<PathBuf, PathError> {
    let trimmed = stored.trim();
    if trimmed.is_empty() {
        return Err(PathError::Empty);
    }
    let normalized = trimmed.replace('\\', "/");
    let relative = normalized.trim_start_matches('/');
    if relative.is_empty() {
        return Err(PathError::Empty);
    }
    let candidate = Path::new(relative);
    let mut resolved = root.to_path_buf();
    for component in candidate.components() {
        match component {
            Component::Normal(part) => resolved.push(part),
            Component::CurDir => {}
            Component::ParentDir => return Err(PathError::Escapes),
            Component::RootDir => return Err(PathError::Absolute),
            Component::Prefix(_) => return Err(PathError::Absolute),
        }
    }
    if resolved == root {
        return Err(PathError::Empty);
    }
    Ok(resolved)
}

/// Deterministic published path of one derivative. Being derived only from the
/// source identity and the width, it never collides and never traverses.
pub fn derivative_relative_path(
    source_kind: &str,
    source_id: &str,
    width: u32,
    format: &str,
) -> String {
    format!("{source_kind}/{source_id}/{width}.{format}")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn root() -> PathBuf {
        PathBuf::from("/srv/public")
    }

    #[test]
    fn accepts_a_stored_web_path() {
        let resolved = resolve_under(&root(), "/assets/admin/img/products/product-1.jpg").unwrap();
        assert_eq!(
            resolved,
            root().join("assets/admin/img/products/product-1.jpg")
        );
    }

    #[test]
    fn accepts_a_plain_relative_path() {
        let resolved = resolve_under(&root(), "assets/x.png").unwrap();
        assert_eq!(resolved, root().join("assets/x.png"));
    }

    #[test]
    fn ignores_current_directory_segments() {
        let resolved = resolve_under(&root(), "./assets/./x.png").unwrap();
        assert_eq!(resolved, root().join("assets/x.png"));
    }

    #[test]
    fn rejects_traversal() {
        assert_eq!(
            resolve_under(&root(), "../etc/passwd"),
            Err(PathError::Escapes)
        );
        assert_eq!(
            resolve_under(&root(), "/assets/../../etc/passwd"),
            Err(PathError::Escapes)
        );
        assert_eq!(
            resolve_under(&root(), "assets/../../x"),
            Err(PathError::Escapes)
        );
    }

    #[test]
    fn rejects_backslash_traversal() {
        assert_eq!(
            resolve_under(&root(), r"..\windows\system32"),
            Err(PathError::Escapes)
        );
    }

    #[test]
    fn rejects_empty_paths() {
        assert_eq!(resolve_under(&root(), ""), Err(PathError::Empty));
        assert_eq!(resolve_under(&root(), "   "), Err(PathError::Empty));
        assert_eq!(resolve_under(&root(), "/"), Err(PathError::Empty));
        assert_eq!(resolve_under(&root(), "///"), Err(PathError::Empty));
    }

    #[test]
    fn derivative_paths_are_deterministic() {
        let path = derivative_relative_path(
            "product_media",
            "772d97ae-22c3-9684-0595-fc8205ff5b7d",
            320,
            "webp",
        );
        assert_eq!(
            path,
            "product_media/772d97ae-22c3-9684-0595-fc8205ff5b7d/320.webp"
        );
        assert_eq!(
            path,
            derivative_relative_path(
                "product_media",
                "772d97ae-22c3-9684-0595-fc8205ff5b7d",
                320,
                "webp"
            )
        );
    }

    #[test]
    fn derivative_paths_stay_inside_their_root() {
        let path = derivative_relative_path(
            "product_media",
            "772d97ae-22c3-9684-0595-fc8205ff5b7d",
            320,
            "webp",
        );
        assert!(resolve_under(&root(), &path).is_ok());
    }
}
