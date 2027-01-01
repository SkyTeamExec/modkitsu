//! What the launcher does, without a window: the app only shows it.

use std::{
    fs, io,
    path::{Component, Path, PathBuf},
    time::{Duration, SystemTime, UNIX_EPOCH},
};

use serde::de::DeserializeOwned;

pub mod archive;
pub mod auth;
pub mod content;
pub mod download;
pub mod instance;
pub mod java;
pub mod keys;
pub mod launch;
pub mod loader;
pub mod local;
pub mod loopback;
pub mod meta;
pub mod modkitsu;
pub mod offline;
pub mod pack;
pub mod relay;
pub mod secrets;
pub mod server;
pub mod settings;
pub mod share;
pub mod versions;

#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("the disk: {0}")]
    Io(#[from] io::Error),
    #[error("the network: {}", chain(.0))]
    Http(#[from] reqwest::Error),
    #[error("an answer that cannot be read: {0}")]
    Json(#[from] serde_json::Error),
    #[error("an archive that cannot be read: {0}")]
    Zip(#[from] zip::result::ZipError),
    /// Said to people as it is.
    #[error("{0}")]
    Said(String),
}
pub type Result<T> = std::result::Result<T, Error>;

/// An error in words that are ours.
pub fn said<T>(words: impl Into<String>) -> Result<T> {
    Err(Error::Said(words.into()))
}

/// reqwest only says "error sending request"; what went wrong is in its sources.
/// The address is left out, as it can carry a code from signing in.
fn chain(error: &reqwest::Error) -> String {
    let mut text = match error.status() {
        Some(status) => format!("the server answered {status}"),
        None if error.is_timeout() => "no answer in time".to_owned(),
        None => "no connection".to_owned(),
    };
    let mut source = std::error::Error::source(error);
    while let Some(cause) = source {
        text = format!("{text}: {cause}");
        source = cause.source();
    }
    text
}

/// Replaces a file whole: a crash or a full disk leaves the old one.
pub(crate) fn write(path: &Path, content: &[u8]) -> io::Result<()> {
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir)?;
    }
    let mut new = path.as_os_str().to_owned();
    new.push(".new");
    fs::write(&new, content)?;
    fs::rename(new, path)
}

pub(crate) fn now() -> u64 {
    let since = SystemTime::now().duration_since(UNIX_EPOCH);
    since.map_or(0, |t| t.as_secs())
}

/// Joins a path that somebody else wrote, if it stays inside on every system.
pub fn inside(base: &Path, path: &str) -> Result<PathBuf> {
    let bad = |part: &str| {
        let stem = part
            .split('.')
            .next()
            .unwrap_or_default()
            .trim_end()
            .to_ascii_uppercase();
        let device = matches!(stem.as_str(), "CON" | "PRN" | "AUX" | "NUL")
            || (stem.len() == 4
                && (stem.starts_with("COM") || stem.starts_with("LPT"))
                && stem.ends_with(|c: char| c.is_ascii_digit()));
        // `:` is a drive or a hidden stream on Windows, and it drops dots and spaces at the end.
        device || part.is_empty() || part.ends_with(['.', ' ']) || part.contains(['\\', ':', '\0'])
    };
    let relative = Path::new(path);
    let normal = relative.components().all(|c| matches!(c, Component::Normal(_)));
    if !normal || path.split('/').any(bad) {
        return said(format!("“{path}” would leave its folder"));
    }
    Ok(base.join(relative))
}

/// Reads JSON from an address, or what it said last time when it cannot be reached.
/// The flag says that it is from last time.
pub(crate) async fn kept<T: DeserializeOwned>(
    client: &reqwest::Client,
    url: &str,
    cache: &Path,
) -> Result<(T, bool)> {
    let fetch = async {
        let answer = client.get(url).timeout(Duration::from_secs(15)).send();
        let json = answer.await?.error_for_status()?.bytes().await?;
        Ok((serde_json::from_slice(&json)?, json))
    };
    match fetch.await {
        Ok((value, json)) => {
            // The answer is good even if it cannot be kept.
            let _ = write(cache, &json);
            Ok((value, false))
        }
        Err(cause) => fs::read(cache)
            .ok()
            .and_then(|json| serde_json::from_slice(&json).ok())
            .map(|value| (value, true))
            .ok_or(cause),
    }
}
