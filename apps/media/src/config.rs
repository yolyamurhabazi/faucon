use std::env;
use std::path::PathBuf;

/// Runtime configuration, read once from the environment.
///
/// Nothing is guessed: a missing root or database URL stops the worker instead
/// of silently writing somewhere unexpected.
#[derive(Debug, Clone)]
pub struct Config {
    pub postgres_url: String,
    pub source_root: PathBuf,
    pub derivative_root: PathBuf,
    pub worker_id: String,
    /// 0 means "run until the queue is empty, then keep polling".
    pub max_jobs: u32,
    /// Hard ceiling on decoded pixels, so a crafted image cannot exhaust memory.
    pub max_pixels: u64,
    pub poll_interval_ms: u64,
    pub exit_when_idle: bool,
}

#[derive(Debug)]
pub enum ConfigError {
    Missing(&'static str),
    Invalid(&'static str),
}

impl std::fmt::Display for ConfigError {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            ConfigError::Missing(name) => write!(formatter, "{name} is required"),
            ConfigError::Invalid(name) => write!(formatter, "{name} is invalid"),
        }
    }
}

impl std::error::Error for ConfigError {}

fn required(name: &'static str) -> Result<String, ConfigError> {
    match env::var(name) {
        Ok(value) if !value.trim().is_empty() => Ok(value),
        _ => Err(ConfigError::Missing(name)),
    }
}

fn number(name: &'static str, fallback: u64, maximum: u64) -> Result<u64, ConfigError> {
    match env::var(name) {
        Err(_) => Ok(fallback),
        Ok(raw) if raw.trim().is_empty() => Ok(fallback),
        Ok(raw) => {
            let parsed: u64 = raw.trim().parse().map_err(|_| ConfigError::Invalid(name))?;
            if parsed > maximum {
                return Err(ConfigError::Invalid(name));
            }
            Ok(parsed)
        }
    }
}

fn flag(name: &str, fallback: bool) -> bool {
    match env::var(name) {
        Ok(raw) => matches!(
            raw.trim().to_ascii_lowercase().as_str(),
            "1" | "true" | "yes"
        ),
        Err(_) => fallback,
    }
}

impl Config {
    pub fn from_env() -> Result<Self, ConfigError> {
        let postgres_url = required("LMS_POSTGRES_URL")?;
        let source_root = PathBuf::from(required("LMS_MEDIA_SOURCE_ROOT")?);
        let derivative_root = PathBuf::from(required("LMS_MEDIA_DERIVATIVE_ROOT")?);
        let worker_id = match env::var("LMS_MEDIA_WORKER_ID") {
            Ok(value) if !value.trim().is_empty() => value.trim().to_string(),
            _ => default_worker_id(),
        };
        if worker_id.len() > 120 {
            return Err(ConfigError::Invalid("LMS_MEDIA_WORKER_ID"));
        }
        Ok(Config {
            postgres_url,
            source_root,
            derivative_root,
            worker_id,
            max_jobs: number("LMS_MEDIA_MAX_JOBS", 0, 10_000)? as u32,
            max_pixels: number("LMS_MEDIA_MAX_PIXELS", 40_000_000, 400_000_000)?,
            poll_interval_ms: number("LMS_MEDIA_POLL_INTERVAL_MS", 1_000, 60_000)?,
            exit_when_idle: flag("LMS_MEDIA_EXIT_WHEN_IDLE", false),
        })
    }
}

fn default_worker_id() -> String {
    let host = env::var("HOSTNAME").unwrap_or_else(|_| "unknown-host".to_string());
    format!("{host}:{}", std::process::id())
}
