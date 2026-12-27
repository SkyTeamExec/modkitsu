use std::{
    collections::HashMap,
    fs,
    path::{Path, PathBuf},
};

use serde::Deserialize;

use crate::{
    Result,
    download::{self, File, Progress, Sum},
    inside, kept,
    meta::{Meta, Platform},
    said,
};

const ALL: &str = "https://launchermeta.mojang.com/v1/products/java-runtime/2ec0cc96c44e5a76b9c8b7c39df7210883d12871/all.json";

#[derive(Deserialize)]
struct Build {
    manifest: Source,
    version: Name,
}
#[derive(Deserialize)]
struct Name {
    name: String,
}
#[derive(Deserialize)]
struct Source {
    url: String,
    sha1: String,
    size: u64,
}
#[derive(Deserialize)]
struct Manifest {
    files: HashMap<String, Entry>,
}
#[derive(Deserialize)]
#[serde(tag = "type", rename_all = "lowercase")]
enum Entry {
    Directory,
    File {
        downloads: Downloads,
        #[serde(default)]
        executable: bool,
    },
    Link {
        target: String,
    },
}
#[derive(Deserialize)]
struct Downloads {
    raw: Source,
}

/// Mojang's name for a system. ARM runs the builds for Intel where the game needs them.
fn system(meta: &Meta, platform: Platform) -> Result<&'static str> {
    Ok(match (platform.os, platform.arch) {
        ("windows", "arm64") if meta.for_arm(platform) => "windows-arm64",
        ("windows", "x86") => "windows-x86",
        ("windows", _) => "windows-x64",
        ("osx", "arm64") if meta.for_arm(platform) => "mac-os-arm64",
        ("osx", _) => "mac-os",
        ("linux", "x86_64") => "linux",
        ("linux", "x86") => "linux-i386",
        _ => {
            return said(
                "Mojang has no Java for this computer. Choose your own in the options of the instance.",
            );
        }
    })
}

fn program(home: &Path, system: &str) -> PathBuf {
    match system.split('-').next() {
        Some("windows") => home.join("bin/javaw.exe"),
        Some("mac") => home.join("jre.bundle/Contents/Home/bin/java"),
        _ => home.join("bin/java"),
    }
}

/// The Java that a version needs, as Mojang builds it. The one from last time does without a connection.
pub async fn get(
    client: &reqwest::Client,
    dir: &Path,
    meta: &Meta,
    platform: Platform,
    progress: &Progress,
) -> Result<PathBuf> {
    let system = system(meta, platform)?;
    let component = meta.java();
    let (all, _) =
        kept::<HashMap<String, HashMap<String, Vec<Build>>>>(client, ALL, &dir.join("cache/java.json"))
            .await?;
    let build = all
        .get(system)
        .and_then(|s| s.get(component))
        .and_then(|b| b.first());
    let Some(Build { manifest, version }) = build else {
        return said(format!("Mojang has no Java for {} on this system.", meta.id));
    };
    let home = inside(
        &dir.join("java"),
        &format!("{system}-{component}-{}", version.name),
    )?;
    let done = home.join(".complete");
    let program = program(&home, system);
    if done.exists() && program.exists() {
        return Ok(program);
    }
    let list = dir.join("cache").join(format!("java-{system}-{component}.json"));
    let _ = fs::remove_file(&list);
    let file = File {
        url: manifest.url.clone(),
        path: list.clone(),
        sum: Some(Sum::Sha1(manifest.sha1.clone())),
        size: Some(manifest.size),
        executable: false,
    };
    download::fetch(client, vec![file], progress).await?;
    let manifest: Manifest = serde_json::from_slice(&fs::read(list)?)?;
    let (mut files, mut links) = (Vec::new(), Vec::new());
    for (path, entry) in manifest.files {
        let path = inside(&home, &path)?;
        match entry {
            Entry::Directory => fs::create_dir_all(path)?,
            Entry::File {
                downloads: Downloads { raw },
                executable,
            } => files.push(File {
                url: raw.url,
                path,
                sum: Some(Sum::Sha1(raw.sha1)),
                size: Some(raw.size),
                executable,
            }),
            Entry::Link { target } => links.push((path, target)),
        }
    }
    download::fetch(client, files, progress).await?;
    for (path, target) in links {
        link(&path, &target)?;
    }
    fs::write(done, "")?;
    Ok(program)
}

#[cfg(unix)]
fn link(path: &Path, target: &str) -> Result<()> {
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir)?;
    }
    let _ = fs::remove_file(path);
    Ok(std::os::unix::fs::symlink(target, path)?)
}

/// Mojang's builds for Windows have none.
#[cfg(not(unix))]
fn link(_: &Path, _: &str) -> Result<()> {
    Ok(())
}
