use std::{
    collections::HashSet,
    fs,
    io::{Read, Write},
    path::PathBuf,
    sync::{
        Mutex,
        atomic::{AtomicU64, Ordering::Relaxed},
    },
    time::Duration,
};

use futures_util::{StreamExt, TryStreamExt, stream};
use reqwest::{StatusCode, header};
use sha1::{Digest, Sha1};
use sha2::{Sha256, Sha512};

use crate::{Result, said};

/// Most files are tiny, so they wait for answers rather than for bytes.
const AT_ONCE: usize = 32;
const TRIES: u32 = 4;

/// The body of an answer, if it has at most so many bytes. Proxies do not always say how many there are.
pub async fn small(mut answer: reqwest::Response, most: usize) -> Result<Vec<u8>> {
    let mut body = Vec::new();
    while let Some(chunk) = answer.chunk().await? {
        if body.len() + chunk.len() > most {
            return said("This file is too large.");
        }
        body.extend_from_slice(&chunk);
    }
    Ok(body)
}

/// What a file has to be, in hexadecimal as its maker says it.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Sum {
    Sha1(String),
    Sha256(String),
    Sha512(String),
}

enum Hasher {
    Sha1(Sha1),
    Sha256(Sha256),
    Sha512(Sha512),
    None,
}

impl Hasher {
    fn of(sum: Option<&Sum>) -> Self {
        match sum {
            Some(Sum::Sha1(_)) => Self::Sha1(Sha1::new()),
            Some(Sum::Sha256(_)) => Self::Sha256(Sha256::new()),
            Some(Sum::Sha512(_)) => Self::Sha512(Sha512::new()),
            None => Self::None,
        }
    }
    fn update(&mut self, bytes: &[u8]) {
        match self {
            Self::Sha1(h) => h.update(bytes),
            Self::Sha256(h) => h.update(bytes),
            Self::Sha512(h) => h.update(bytes),
            Self::None => {}
        }
    }
    fn is(self, sum: Option<&Sum>) -> bool {
        let (got, want) = match (self, sum) {
            (Self::Sha1(h), Some(Sum::Sha1(want))) => (hex(&h.finalize()), want),
            (Self::Sha256(h), Some(Sum::Sha256(want))) => (hex(&h.finalize()), want),
            (Self::Sha512(h), Some(Sum::Sha512(want))) => (hex(&h.finalize()), want),
            _ => return true,
        };
        got.eq_ignore_ascii_case(want)
    }
}

pub(crate) fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

pub(crate) fn sha512(path: &std::path::Path) -> std::io::Result<String> {
    let mut hash = Hasher::Sha512(Sha512::new());
    read(path, &mut hash)?;
    Ok(match hash {
        Hasher::Sha512(h) => hex(&h.finalize()),
        _ => unreachable!(),
    })
}

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct File {
    pub url: String,
    pub path: PathBuf,
    /// Without one, only HTTPS vouches for the file.
    pub sum: Option<Sum>,
    pub size: Option<u64>,
    pub executable: bool,
}

impl File {
    /// It is there. Files only get their name once they were checked, so its size is enough.
    pub fn there(&self) -> bool {
        let size = self.size;
        fs::metadata(&self.path).is_ok_and(|m| m.is_file() && size.is_none_or(|s| s == m.len()))
    }

    /// It is there and still what it has to be.
    pub fn matches(&self) -> Result<bool> {
        if !self.there() {
            return Ok(false);
        }
        let mut hash = Hasher::of(self.sum.as_ref());
        read(&self.path, &mut hash)?;
        Ok(hash.is(self.sum.as_ref()))
    }

    fn part(&self) -> PathBuf {
        let mut name = self.path.as_os_str().to_owned();
        name.push(".part");
        name.into()
    }
}

fn read(path: &std::path::Path, hash: &mut Hasher) -> std::io::Result<u64> {
    let (mut file, mut buffer, mut all) = (fs::File::open(path)?, vec![0; 1 << 16], 0);
    loop {
        match file.read(&mut buffer)? {
            0 => return Ok(all),
            n => {
                hash.update(&buffer[..n]);
                all += n as u64;
            }
        }
    }
}

/// How far a job is, for whoever looks.
#[derive(Debug, Default)]
pub struct Progress {
    pub done: AtomicU64,
    pub total: AtomicU64,
    stage: Mutex<String>,
}

impl Progress {
    pub fn stage(&self) -> String {
        self.stage.lock().map(|s| s.clone()).unwrap_or_default()
    }
    /// Begins the next part of the job.
    pub fn at(&self, stage: &str) {
        if let Ok(mut now) = self.stage.lock() {
            stage.clone_into(&mut now);
        }
        self.done.store(0, Relaxed);
        self.total.store(0, Relaxed);
    }
}

/// Fetches what is not there yet. A file only gets its name once its sum is right, and what
/// arrived before a connection broke is kept for the next try. Dropping it stops everything.
pub async fn fetch(client: &reqwest::Client, files: Vec<File>, progress: &Progress) -> Result<()> {
    let mut seen = HashSet::new();
    let missing: Vec<File> = files
        .into_iter()
        .filter(|f| seen.insert(f.path.clone()) && !f.there())
        .collect();
    let size = missing.iter().filter_map(|f| f.size).sum();
    progress.total.fetch_add(size, Relaxed);
    stream::iter(missing.into_iter().map(|file| one(client, file, progress)))
        .buffer_unordered(AT_ONCE)
        .try_collect()
        .await
}

async fn one(client: &reqwest::Client, file: File, progress: &Progress) -> Result<()> {
    let file = &file;
    if let Some(dir) = file.path.parent() {
        fs::create_dir_all(dir)?;
    }
    let mut tries = 1;
    loop {
        let mut counted = 0;
        let problem = match attempt(client, file, progress, &mut counted).await {
            Ok(()) => return Ok(()),
            Err(problem) => problem,
        };
        // It is counted anew by the next try.
        progress.done.fetch_sub(counted, Relaxed);
        let hopeless = match &problem {
            crate::Error::Http(e) => e.status().is_some_and(|s| {
                s.is_client_error() && s != StatusCode::TOO_MANY_REQUESTS && s != StatusCode::REQUEST_TIMEOUT
            }),
            crate::Error::Io(_) => true,
            _ => false,
        };
        if hopeless || tries == TRIES {
            let name = file.path.file_name().unwrap_or_default().to_string_lossy();
            return said(format!("“{name}” could not be downloaded. {problem}"));
        }
        tokio::time::sleep(Duration::from_millis(400 << tries)).await;
        tries += 1;
    }
}

async fn attempt(
    client: &reqwest::Client,
    file: &File,
    progress: &Progress,
    counted: &mut u64,
) -> Result<()> {
    let part = file.part();
    let mut hash = Hasher::of(file.sum.as_ref());
    // Without a sum nobody would notice that the file changed in between.
    let mut have = match file.sum {
        Some(_) if part.exists() => read(&part, &mut hash)?,
        _ => 0,
    };
    let mut ask = client.get(&file.url);
    if have > 0 {
        ask = ask.header(header::RANGE, format!("bytes={have}-"));
    }
    let answer = ask.send().await?;
    // The part is all there is, or more than that.
    let whole = answer.status() == StatusCode::RANGE_NOT_SATISFIABLE;
    let answer = if whole {
        None
    } else {
        Some(answer.error_for_status()?)
    };
    if answer
        .as_ref()
        .is_some_and(|a| a.status() != StatusCode::PARTIAL_CONTENT)
    {
        have = 0;
        hash = Hasher::of(file.sum.as_ref());
    }
    let mut out = if have == 0 {
        fs::File::create(&part)?
    } else {
        fs::OpenOptions::new().append(true).open(&part)?
    };
    let mut count = |n: u64| {
        *counted += n;
        progress.done.fetch_add(n, Relaxed);
    };
    count(have);
    if let Some(mut answer) = answer {
        while let Some(chunk) = answer.chunk().await? {
            hash.update(&chunk);
            out.write_all(&chunk)?;
            count(chunk.len() as u64);
        }
    }
    drop(out);
    if !hash.is(file.sum.as_ref()) {
        fs::remove_file(&part)?;
        return said("What arrived is not the file that its maker describes.");
    }
    #[cfg(unix)]
    if file.executable {
        use std::os::unix::fs::PermissionsExt;
        fs::set_permissions(&part, fs::Permissions::from_mode(0o755))?;
    }
    Ok(fs::rename(part, &file.path)?)
}
