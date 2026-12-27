use std::path::Path;

use serde::{Deserialize, Serialize};

use crate::{
    download::{self, File, Progress, Sum},
    meta::Meta,
};

pub const MANIFEST: &str = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json";

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Version {
    pub id: String,
    /// `release`, `snapshot`, `old_beta` or `old_alpha`; text, as Mojang may add one.
    #[serde(rename(deserialize = "type"))]
    pub kind: String,
    #[serde(rename(deserialize = "releaseTime"))]
    pub released: String,
    #[serde(skip_serializing)]
    pub url: String,
    #[serde(skip_serializing, default)]
    pub sha1: String,
}

#[derive(Debug, Serialize, Deserialize)]
pub struct Latest {
    pub release: String,
    pub snapshot: String,
}

#[derive(Debug, Serialize, Deserialize)]
pub struct Versions {
    pub latest: Latest,
    pub versions: Vec<Version>,
    /// It is the list from last time, because Mojang could not be reached.
    #[serde(skip_deserializing)]
    pub offline: bool,
}

/// Every version there is, newest first, from `url`; without a connection, the ones seen last.
pub async fn list(client: &reqwest::Client, url: &str, dir: &Path) -> crate::Result<Versions> {
    let cache = dir.join("cache").join("versions.json");
    let (versions, offline) = crate::kept::<Versions>(client, url, &cache).await?;
    Ok(Versions { offline, ..versions })
}

/// What Mojang says about one version.
pub async fn meta(client: &reqwest::Client, dir: &Path, version: &Version) -> crate::Result<Meta> {
    let path = dir
        .join("versions")
        .join(&version.id)
        .join(format!("{}.json", version.id));
    let file = File {
        url: version.url.clone(),
        path: path.clone(),
        sum: Some(Sum::Sha1(version.sha1.clone())),
        ..File::default()
    };
    // Mojang corrects old ones, so the one here may be out of date.
    if !file.matches()? {
        let _ = std::fs::remove_file(&path);
    }
    download::fetch(client, vec![file], &Progress::default()).await?;
    Ok(serde_json::from_slice(&std::fs::read(path)?)?)
}
