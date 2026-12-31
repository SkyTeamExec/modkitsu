//! Modpacks: those of Modrinth (`.mrpack`) and of ModKitsu (docs/modpack-format.md).

use std::{
    collections::HashMap,
    fs,
    io::{Seek, Write},
    path::{Path, PathBuf},
};

use reqwest::Url;
use serde::{Deserialize, Serialize};
use serde_json::json;
use zip::{ZipWriter, write::SimpleFileOptions};

use crate::{
    Result, archive,
    content::{Sites, Source},
    download::{self, File, Progress, Sum},
    inside,
    instance::{Instance, Instances, Item, Pack},
    loader::Loader,
    said,
};

const MODRINTH: &str = "modrinth.index.json";
const MODKITSU: &str = "modkitsu.modpack.json";
/// From which a pack may fetch files, as its format says.
const HOSTS: [&str; 4] = [
    "cdn.modrinth.com",
    "github.com",
    "raw.githubusercontent.com",
    "gitlab.com",
];

#[derive(Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct Index {
    format_version: u32,
    game: String,
    version_id: String,
    name: String,
    files: Vec<Listed>,
    dependencies: HashMap<String, String>,
}
#[derive(Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
struct Listed {
    path: String,
    hashes: Hashes,
    #[serde(skip_serializing_if = "Option::is_none")]
    env: Option<Env>,
    downloads: Vec<String>,
    file_size: u64,
}
#[derive(Serialize, Deserialize)]
struct Hashes {
    sha1: String,
    sha512: String,
}
#[derive(Serialize, Deserialize)]
struct Env {
    client: String,
    server: String,
}

#[derive(Deserialize)]
struct Manifest {
    format: String,
    name: String,
    game_version: String,
    loader: String,
    files: Vec<Own>,
}
#[derive(Deserialize)]
struct Own {
    path: String,
    sha512: String,
    size: u64,
    side: String,
}

/// What a pack asks for, whatever its format.
struct Plan {
    name: String,
    game: String,
    loader: Loader,
    build: Option<String>,
    files: Vec<(String, File)>,
}

const LOADERS: [(&str, Loader); 4] = [
    ("fabric-loader", Loader::Fabric),
    ("quilt-loader", Loader::Quilt),
    ("neoforge", Loader::NeoForge),
    ("forge", Loader::Forge),
];

fn modrinth(json: &[u8]) -> Result<Plan> {
    let index: Index = serde_json::from_slice(json)?;
    if index.format_version != 1 || index.game != "minecraft" {
        return said("This modpack is of a newer kind than the launcher knows.");
    }
    let Some(game) = index.dependencies.get("minecraft").cloned() else {
        return said("The modpack does not say for which version of Minecraft it is.");
    };
    let found = LOADERS
        .iter()
        .find_map(|(name, loader)| Some((*loader, index.dependencies.get(*name)?)));
    let (loader, build) = match found {
        // Forge itself also names the version of the game.
        Some((Loader::Forge, build)) => (Loader::Forge, Some(format!("{game}-{build}"))),
        Some((Loader::NeoForge, build)) if game == "1.20.1" => {
            (Loader::NeoForge, Some(format!("{game}-{build}")))
        }
        Some((loader, build)) => (loader, Some(build.clone())),
        None => (Loader::Vanilla, None),
    };
    let mut files = Vec::new();
    for file in index.files {
        if file.env.as_ref().is_some_and(|e| e.client == "unsupported") {
            continue;
        }
        let allowed = |url: &&String| {
            Url::parse(url)
                .is_ok_and(|u| u.scheme() == "https" && u.host_str().is_some_and(|h| HOSTS.contains(&h)))
        };
        let Some(url) = file.downloads.iter().find(allowed) else {
            return said(format!(
                "“{}” comes from a server that modpacks may not use.",
                file.path
            ));
        };
        let about = File {
            url: url.clone(),
            sum: Some(Sum::Sha512(file.hashes.sha512)),
            size: Some(file.file_size),
            ..File::default()
        };
        files.push((file.path, about));
    }
    Ok(Plan {
        name: index.name,
        game,
        loader,
        build,
        files,
    })
}

async fn modkitsu(sites: &Sites, json: &[u8]) -> Result<Plan> {
    let manifest: Manifest = serde_json::from_slice(json)?;
    if manifest.format != "modkitsu.modpack.v1" {
        return said("This modpack is of a newer kind than the launcher knows.");
    }
    let Ok(loader) = serde_json::from_value(json!(manifest.loader)) else {
        return said(format!(
            "The launcher does not know the loader “{}”.",
            manifest.loader
        ));
    };
    let ours: Vec<Own> = manifest
        .files
        .into_iter()
        .filter(|f| f.side != "server")
        .collect();
    let sums: Vec<String> = ours.iter().map(|f| f.sha512.clone()).collect();
    let found = sites.lookup(&sums).await?;
    let mut files = Vec::new();
    for file in ours {
        let Some(url) = found.get(&file.sha512) else {
            return said(format!("“{}” is no longer on ModKitsu.", file.path));
        };
        let about = File {
            url: url.clone(),
            sum: Some(Sum::Sha512(file.sha512)),
            size: Some(file.size),
            ..File::default()
        };
        files.push((file.path, about));
    }
    Ok(Plan {
        name: manifest.name,
        game: manifest.game_version,
        loader,
        build: None,
        files,
    })
}

impl Sites {
    /// Where ModKitsu has files with these sums.
    async fn lookup(&self, sums: &[String]) -> Result<HashMap<String, String>> {
        #[derive(Deserialize)]
        struct Answer {
            items: Vec<Match>,
        }
        #[derive(Deserialize)]
        struct Match {
            sha512: String,
            version_id: String,
        }
        let mut all = HashMap::new();
        for some in sums.chunks(100) {
            let url = format!("{}/v1/files/lookup", self.modkitsu);
            let answer = self
                .client
                .post(url)
                .json(&json!({"sha512s": some}))
                .send()
                .await?;
            for Match { sha512, version_id } in answer.error_for_status()?.json::<Answer>().await?.items {
                let url = format!(
                    "{}/v1/versions/{version_id}/download?sha512={sha512}",
                    self.modkitsu
                );
                all.insert(sha512, url);
            }
        }
        Ok(all)
    }
}

/// Makes an instance out of a pack. If something fails, nothing of it stays.
pub async fn import(
    sites: &Sites,
    instances: &Instances,
    path: &Path,
    from: Option<(Pack, String)>,
    progress: &Progress,
) -> Result<Instance> {
    progress.at("Reading the modpack");
    let mut archive = archive::open(path)?;
    let plan = if let Some(json) = archive::read(&mut archive, MODRINTH)? {
        modrinth(&json)?
    } else if let Some(json) = archive::read(&mut archive, MODKITSU)? {
        modkitsu(sites, &json).await?
    } else {
        return said("This file is no modpack of Modrinth or ModKitsu.");
    };
    let (pack, icon) = from.map_or((None, String::new()), |(pack, icon)| (Some(pack), icon));
    let instance = instances.create(Instance {
        name: plan.name.trim().chars().take(80).collect(),
        icon,
        game: plan.game,
        loader: plan.loader,
        build: plan.build,
        pack,
        ..Instance::default()
    })?;
    let fill = async {
        let game = instances.game(&instance.id)?;
        let mut files = Vec::new();
        for (path, file) in plan.files {
            files.push(File {
                path: inside(&game, &path)?,
                ..file
            });
        }
        progress.at("Downloading the modpack");
        download::fetch(&sites.client, files, progress).await?;
        progress.at("Unpacking the modpack");
        // Those for players last, so they win.
        for folder in ["overrides/", "client-overrides/"] {
            archive::unpack(&mut archive, &game, |name| {
                name.strip_prefix(folder).map(str::to_owned)
            })?;
        }
        recognise(sites, instances, &instance.id).await
    };
    let filled = fill.await;
    if filled.is_err() {
        let _ = instances.delete(&instance.id);
    }
    filled
}

/// Finds out where the files of an instance are from that came without the launcher. What no site knows,
/// or all without a connection, stays a file like any other, only without updates.
pub async fn recognise(sites: &Sites, instances: &Instances, id: &str) -> Result<Instance> {
    let instance = instances.look(id)?;
    let unknown = instance.items.iter().filter(|i| i.source.is_none());
    let files = unknown
        .map(|i| Ok((i.sha512.clone(), instances.path(id, i.kind, &i.file, i.on)?)))
        .collect::<Result<Vec<_>>>()?;
    if files.is_empty() {
        return Ok(instance);
    }
    let known = sites.identify(&files).await?;
    // Something may have been changed in the meantime.
    let mut instance = instances.look(id)?;
    for item in instance.items.iter_mut().filter(|i| i.source.is_none()) {
        let Some(is) = known.get(&item.sha512).filter(|w| w.kind == item.kind) else {
            continue;
        };
        item.title.clone_from(&is.title);
        item.icon.clone_from(&is.icon);
        item.marks.clone_from(&is.marks);
        item.number.clone_from(&is.release.number);
        item.published.clone_from(&is.release.published);
        item.source = Some(is.release.source);
        item.project = Some(is.release.project.clone());
        item.release = Some(is.release.id.clone());
    }
    instances.save(&instance)?;
    // By their names, which are others now.
    instances.look(id)
}

/// Adds the files of a folder to an archive, under `prefix`.
pub(crate) fn add_folder<W: Write + Seek>(
    zip: &mut ZipWriter<W>,
    base: &Path,
    folder: &str,
    prefix: &str,
    keep: &dyn Fn(&str) -> bool,
) -> Result<()> {
    let mut open = vec![folder.to_owned()];
    while let Some(folder) = open.pop() {
        for entry in fs::read_dir(base.join(&folder)).into_iter().flatten() {
            let entry = entry?;
            let Ok(name) = entry.file_name().into_string() else {
                continue;
            };
            let path = format!("{folder}/{name}");
            let kind = entry.file_type()?;
            if kind.is_dir() {
                open.push(path);
            } else if kind.is_file() && keep(&path) {
                // The game holds this one while a world is open, and makes it anew.
                if name == "session.lock" {
                    continue;
                }
                add_file(zip, &entry.path(), &format!("{prefix}{path}"))?;
            }
        }
    }
    Ok(())
}

fn add_file<W: Write + Seek>(zip: &mut ZipWriter<W>, from: &Path, name: &str) -> Result<()> {
    let mut file = fs::File::open(from)?;
    let large = file.metadata()?.len() > u64::from(u32::MAX);
    zip.start_file(name, SimpleFileOptions::default().large_file(large))?;
    std::io::copy(&mut file, zip)?;
    Ok(())
}

/// Writes an instance as a pack for other people: its mods and their settings, but no worlds,
/// logs or options of the person.
pub async fn export(
    sites: &Sites,
    instances: &Instances,
    id: &str,
    source: Source,
    version: &str,
    to: &Path,
) -> Result<()> {
    let instance = instances.look(id)?;
    let version = version.trim();
    if version.is_empty() || version.len() > 32 {
        return said("The version needs 1 to 32 characters.");
    }
    let on: Vec<&Item> = instance.items.iter().filter(|i| i.on).collect();
    let path = |i: &Item| format!("{}/{}", i.kind.folder(), i.file);
    let (listed, rest): (Vec<&Item>, Vec<&Item>) = on.into_iter().partition(|i| i.source == Some(source));
    let (name, manifest) = match source {
        Source::Modrinth => {
            let mut files = Vec::new();
            for item in listed {
                let release = sites
                    .release(source, item.release.as_deref().unwrap_or_default())
                    .await?;
                let on_disk = instances.game(id)?.join(path(item));
                files.push(Listed {
                    path: path(item),
                    hashes: Hashes {
                        sha1: sha1(&on_disk)?,
                        sha512: item.sha512.clone(),
                    },
                    env: None,
                    downloads: vec![release.file.url],
                    file_size: fs::metadata(on_disk)?.len(),
                });
            }
            let mut dependencies = HashMap::from([("minecraft".to_owned(), instance.game.clone())]);
            if let Some((name, _)) = LOADERS.iter().find(|(_, l)| *l == instance.loader) {
                let build = instance.build.clone().unwrap_or_default();
                let short = build
                    .strip_prefix(&format!("{}-", instance.game))
                    .unwrap_or(&build);
                dependencies.insert((*name).to_owned(), short.to_owned());
            }
            let index = Index {
                format_version: 1,
                game: "minecraft".into(),
                version_id: version.into(),
                name: instance.name.clone(),
                files,
                dependencies,
            };
            (MODRINTH, serde_json::to_vec_pretty(&index)?)
        }
        Source::CurseForge => return said("Modpacks are saved for ModKitsu or Modrinth."),
        Source::ModKitsu => {
            // They only take files that were scanned there.
            if !rest.is_empty() {
                let names: Vec<&str> = rest.iter().take(5).map(|i| i.title.as_str()).collect();
                return said(format!(
                    "A modpack for ModKitsu can only have files from ModKitsu. Not from there: {}.",
                    names.join(", ")
                ));
            }
            let mut files = Vec::new();
            for item in listed {
                let size = fs::metadata(instances.game(id)?.join(path(item)))?.len();
                files.push(json!({"path": path(item), "sha512": item.sha512, "size": size, "side": "both"}));
            }
            let manifest = json!({"format": "modkitsu.modpack.v1", "name": instance.name, "version": version,
                "game_version": instance.game, "loader": instance.loader.name(), "files": files});
            (MODKITSU, serde_json::to_vec_pretty(&manifest)?)
        }
    };
    let part: PathBuf = to.with_extension("part");
    let write = || {
        let game = instances.game(id)?;
        let mut zip = ZipWriter::new(fs::File::create(&part)?);
        zip.start_file(name, SimpleFileOptions::default())?;
        zip.write_all(&manifest)?;
        for item in &rest {
            add_file(
                &mut zip,
                &game.join(path(item)),
                &format!("overrides/{}", path(item)),
            )?;
        }
        let plain = |p: &str| source == Source::Modrinth || !p.to_ascii_lowercase().ends_with(".jar");
        add_folder(&mut zip, &game, "config", "overrides/", &plain)?;
        zip.finish()?;
        Ok(fs::rename(&part, to)?)
    };
    let done = write();
    if done.is_err() {
        let _ = fs::remove_file(&part);
    }
    done
}

pub(crate) fn sha1(path: &Path) -> Result<String> {
    use sha1::{Digest, Sha1};
    Ok(download::hex(&Sha1::digest(fs::read(path)?)))
}
