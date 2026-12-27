//! Mod loaders, each from its own project.

use std::{
    collections::HashMap,
    fs,
    path::{Path, PathBuf},
    process::Stdio,
};

use serde::{Deserialize, Serialize};
use sha1::{Digest, Sha1};

use crate::{
    Result, archive,
    download::{self, File, Progress, Sum, hex},
    inside,
    meta::{Library, Meta, Platform, Shared, allowed, maven},
    said,
};

const FABRIC: &str = "https://meta.fabricmc.net/v2/versions/loader";
const QUILT: &str = "https://meta.quiltmc.org/v3/versions/loader";
const FORGE: &str = "https://maven.minecraftforge.net/net/minecraftforge/forge";
const NEOFORGE: &str = "https://maven.neoforged.net";

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Loader {
    #[default]
    Vanilla,
    Fabric,
    Quilt,
    NeoForge,
    Forge,
}

impl Loader {
    /// As ModKitsu and Modrinth write it.
    pub fn name(self) -> &'static str {
        match self {
            Self::Vanilla => "vanilla",
            Self::Fabric => "fabric",
            Self::Quilt => "quilt",
            Self::NeoForge => "neoforge",
            Self::Forge => "forge",
        }
    }

    /// The loaders whose mods run in it, its own first.
    pub fn runs(self, game: &str) -> &'static [&'static str] {
        match self {
            Self::Vanilla => &[],
            Self::Fabric => &["fabric"],
            Self::Quilt => &["quilt", "fabric"],
            Self::NeoForge if game == "1.20.1" => &["neoforge", "forge"],
            Self::NeoForge => &["neoforge"],
            Self::Forge => &["forge"],
        }
    }
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Build {
    pub version: String,
    pub stable: bool,
}

#[derive(Deserialize)]
struct Listed {
    loader: Named,
}
#[derive(Deserialize)]
struct Named {
    version: String,
    stable: Option<bool>,
}
#[derive(Deserialize)]
struct Published {
    versions: Vec<String>,
}

/// The builds of a loader for a version of the game, newest first. None is a normal answer.
pub async fn builds(client: &reqwest::Client, loader: Loader, game: &str) -> Result<Vec<Build>> {
    let get = async |url: String| {
        let answer = client
            .get(url)
            .timeout(std::time::Duration::from_secs(20))
            .send()
            .await?;
        // Fabric answers 400 for versions it does not know.
        if matches!(answer.status().as_u16(), 400 | 404) {
            Ok(None)
        } else {
            answer.error_for_status().map(Some)
        }
    };
    let versions = match loader {
        Loader::Vanilla => Vec::new(),
        Loader::Fabric | Loader::Quilt => {
            let from = if loader == Loader::Fabric { FABRIC } else { QUILT };
            let Some(answer) = get(format!("{from}/{game}")).await? else {
                return Ok(Vec::new());
            };
            let list = answer.json::<Vec<Listed>>().await?.into_iter();
            return Ok(list
                .map(|l| Build {
                    stable: l.loader.stable.unwrap_or(!l.loader.version.contains('-')),
                    version: l.loader.version,
                })
                .collect());
        }
        Loader::NeoForge => {
            // The first ones still went by the name of Forge.
            let (path, start) = if game == "1.20.1" {
                ("forge", "1.20.1-".to_owned())
            } else {
                ("neoforge", neoforge_prefix(game))
            };
            let url = format!("{NEOFORGE}/api/maven/versions/releases/net/neoforged/{path}");
            let Some(answer) = get(url).await? else {
                return Ok(Vec::new());
            };
            let mut list = answer.json::<Published>().await?.versions;
            list.retain(|v| v.starts_with(&start));
            list
        }
        Loader::Forge => {
            let Some(answer) = get(format!("{FORGE}/maven-metadata.xml")).await? else {
                return Ok(Vec::new());
            };
            forge_builds(&answer.text().await?, game)
        }
    };
    let mut builds: Vec<Build> = versions
        .into_iter()
        .map(|v| Build {
            stable: !v.contains("-beta") && !v.contains("-alpha"),
            version: v,
        })
        .collect();
    builds.sort_by_cached_key(|b| std::cmp::Reverse(numbers(&b.version)));
    Ok(builds)
}

/// NeoForge leaves out the 1 of 1.21.4, and always counts three parts of the newer names.
fn neoforge_prefix(game: &str) -> String {
    let parts: Vec<&str> = game.split('.').collect();
    match parts[..] {
        ["1", minor] => format!("{minor}.0."),
        ["1", minor, patch] => format!("{minor}.{patch}."),
        [year, drop] => format!("{year}.{drop}.0."),
        [year, drop, patch] => format!("{year}.{drop}.{patch}."),
        // Of a snapshot, which is written out.
        _ => format!("0.{game}."),
    }
}

fn forge_builds(xml: &str, game: &str) -> Vec<String> {
    let start = format!("{game}-");
    let all = xml.split("<version>").skip(1).filter_map(|v| v.split('<').next());
    all.filter(|v| v.starts_with(&start)).map(str::to_owned).collect()
}

pub(crate) fn numbers(version: &str) -> Vec<u64> {
    version
        .split(|c: char| !c.is_ascii_digit())
        .filter_map(|n| n.parse().ok())
        .collect()
}

pub struct Setup<'a> {
    pub client: &'a reqwest::Client,
    pub dir: &'a Path,
    pub shared: &'a Shared,
    pub platform: Platform,
    pub java: &'a Path,
    pub progress: &'a Progress,
}

/// Puts a loader on a version of the game and returns the description of both.
/// The files of the game must be there already.
pub async fn install(setup: &Setup<'_>, game: Meta, loader: Loader, build: &str) -> Result<Meta> {
    let on_top = match loader {
        Loader::Vanilla => return Ok(game),
        Loader::Fabric | Loader::Quilt => {
            let from = if loader == Loader::Fabric { FABRIC } else { QUILT };
            let url = format!("{from}/{}/{build}/profile/json", game.id);
            setup
                .client
                .get(url)
                .send()
                .await?
                .error_for_status()?
                .json::<Meta>()
                .await?
        }
        Loader::Forge => {
            installer(
                setup,
                &game,
                &format!("{FORGE}/{build}/forge-{build}-installer.jar"),
            )
            .await?
        }
        Loader::NeoForge => {
            let name = if game.id == "1.20.1" { "forge" } else { "neoforge" };
            let url =
                format!("{NEOFORGE}/releases/net/neoforged/{name}/{build}/{name}-{build}-installer.jar");
            installer(setup, &game, &url).await?
        }
    };
    Ok(game.with(on_top, setup.platform))
}

#[derive(Deserialize)]
struct Data {
    client: String,
}
#[derive(Deserialize)]
struct Processor {
    #[serde(default)]
    sides: Vec<String>,
    jar: String,
    #[serde(default)]
    classpath: Vec<String>,
    #[serde(default)]
    args: Vec<String>,
    #[serde(default)]
    outputs: HashMap<String, String>,
}
#[derive(Deserialize)]
#[serde(untagged)]
enum Profile {
    #[serde(rename_all = "camelCase")]
    Old { install: Old, version_info: Box<Meta> },
    New {
        json: String,
        #[serde(default)]
        libraries: Vec<Library>,
        #[serde(default)]
        data: HashMap<String, Data>,
        #[serde(default)]
        processors: Vec<Processor>,
    },
}
#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct Old {
    path: String,
    file_path: String,
}

/// Does what the installers of Forge and NeoForge do, without their window.
async fn installer(setup: &Setup<'_>, game: &Meta, url: &str) -> Result<Meta> {
    let name = url.rsplit('/').next().unwrap_or_default();
    let jar = inside(&setup.dir.join("cache"), name)?;
    let sum = setup
        .client
        .get(format!("{url}.sha1"))
        .send()
        .await?
        .error_for_status();
    let Ok(sum) = sum else {
        return said("This build has no installer. Choose a newer one.");
    };
    let sum = sum.text().await?.trim().to_owned();
    let file = File {
        url: url.into(),
        path: jar.clone(),
        sum: Some(Sum::Sha1(sum)),
        ..File::default()
    };
    if !file.matches()? {
        let _ = fs::remove_file(&jar);
    }
    download::fetch(setup.client, vec![file], setup.progress).await?;
    let mut archive = archive::open(&jar)?;
    let Some(profile) = archive::read(&mut archive, "install_profile.json")? else {
        return said("This installer is of an unknown kind. Choose another build.");
    };
    let libraries = &setup.shared.libraries;
    let result = match serde_json::from_slice(&profile)? {
        Profile::Old {
            install,
            version_info,
        } => {
            let to = inside(libraries, &maven(&install.path)?)?;
            let Some(universal) = archive::read(&mut archive, &install.file_path)? else {
                return said("The installer lacks the loader itself. Choose another build.");
            };
            crate::write(&to, &universal)?;
            *version_info
        }
        Profile::New {
            json,
            libraries: tools,
            data,
            processors,
        } => {
            let Some(version) = archive::read(&mut archive, json.trim_start_matches('/'))? else {
                return said("The installer lacks its description. Choose another build.");
            };
            archive::unpack(&mut archive, libraries, |n| {
                n.strip_prefix("maven/").map(str::to_owned)
            })?;
            let version: Meta = serde_json::from_slice(&version)?;
            let mut files = Vec::new();
            for library in tools.iter().filter(|l| allowed(&l.rules, setup.platform, &[])) {
                // Those without an address came out of the installer, or are made by it.
                files.extend(library.jar(libraries)?.filter(|f| !f.url.is_empty()));
            }
            setup.progress.at("Downloading the tools of the loader");
            download::fetch(setup.client, files, setup.progress).await?;
            let work = setup.dir.join("cache").join(format!("{name}.data"));
            let mut names = HashMap::new();
            for (key, Data { client }) in data {
                let value = if let Some(path) = client.strip_prefix('/') {
                    let to = inside(&work, path)?;
                    let bytes = archive::read(&mut archive, path)?.unwrap_or_default();
                    crate::write(&to, &bytes)?;
                    to.to_string_lossy().into_owned()
                } else {
                    literal(&client, libraries)?
                };
                names.insert(key, value);
            }
            let path = |p: &Path| p.to_string_lossy().into_owned();
            names.insert("SIDE".into(), "client".into());
            names.insert("MINECRAFT_JAR".into(), path(&game.client(setup.shared)?.path));
            names.insert("MINECRAFT_VERSION".into(), game.id.clone());
            names.insert("ROOT".into(), path(setup.dir));
            names.insert("INSTALLER".into(), path(&jar));
            names.insert("LIBRARY_DIR".into(), path(libraries));
            let ours: Vec<_> = processors
                .iter()
                .filter(|p| p.sides.is_empty() || p.sides.iter().any(|s| s == "client"))
                .collect();
            for (n, processor) in ours.iter().enumerate() {
                setup
                    .progress
                    .at(&format!("Preparing the loader, step {} of {}", n + 1, ours.len()));
                process(setup, processor, &names).await?;
            }
            let _ = fs::remove_dir_all(work);
            version
        }
    };
    let _ = fs::remove_file(jar);
    Ok(result)
}

/// `[a:library:1]` is its path, `'text'` is the text, and the rest is as it stands.
fn literal(value: &str, libraries: &Path) -> Result<String> {
    if let Some(name) = value.strip_prefix('[').and_then(|v| v.strip_suffix(']')) {
        return Ok(inside(libraries, &maven(name)?)?.to_string_lossy().into_owned());
    }
    let quoted = value.strip_prefix('\'').and_then(|v| v.strip_suffix('\''));
    Ok(quoted.unwrap_or(value).to_owned())
}

fn fill(text: &str, names: &HashMap<String, String>, libraries: &Path) -> Result<String> {
    if text.starts_with('[') {
        return literal(text, libraries);
    }
    let mut text = text.to_owned();
    for (name, value) in names {
        text = text.replace(&format!("{{{name}}}"), value);
    }
    literal(&text, libraries)
}

fn made(outputs: &[(PathBuf, String)]) -> bool {
    let right = |(path, sum): &(PathBuf, String)| {
        fs::read(path).is_ok_and(|bytes| hex(&Sha1::digest(bytes)).eq_ignore_ascii_case(sum))
    };
    outputs.iter().all(right)
}

async fn process(setup: &Setup<'_>, processor: &Processor, names: &HashMap<String, String>) -> Result<()> {
    let libraries = &setup.shared.libraries;
    let mut outputs = Vec::new();
    for (path, sum) in &processor.outputs {
        outputs.push((
            PathBuf::from(fill(path, names, libraries)?),
            fill(sum, names, libraries)?,
        ));
    }
    if !outputs.is_empty() && made(&outputs) {
        return Ok(());
    }
    let jar = inside(libraries, &maven(&processor.jar)?)?;
    let mut classpath = vec![jar.clone()];
    for name in &processor.classpath {
        classpath.push(inside(libraries, &maven(name)?)?);
    }
    let classpath: Vec<_> = classpath.iter().map(|p| p.to_string_lossy()).collect();
    let mut args = Vec::new();
    for arg in &processor.args {
        args.push(fill(arg, names, libraries)?);
    }
    let main = main_class(&jar)?;
    let mut command = tokio::process::Command::new(setup.java);
    command
        .arg("-cp")
        .arg(classpath.join(setup.platform.separator()))
        .arg(&main)
        .args(args)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .kill_on_drop(true);
    #[cfg(windows)]
    command.creation_flags(crate::launch::NO_CONSOLE);
    let output = command.output().await?;
    if !output.status.success() || !made(&outputs) {
        let text = [output.stdout, output.stderr].concat();
        let text = String::from_utf8_lossy(&text);
        let end: Vec<&str> = text.lines().rev().take(6).collect();
        let end: Vec<&str> = end.into_iter().rev().collect();
        return said(format!(
            "The loader could not be prepared ({main}). {}",
            end.join(" ")
        ));
    }
    Ok(())
}

fn main_class(jar: &Path) -> Result<String> {
    let manifest = archive::read(&mut archive::open(jar)?, "META-INF/MANIFEST.MF")?.unwrap_or_default();
    let manifest = String::from_utf8_lossy(&manifest);
    let main = manifest.lines().find_map(|l| l.strip_prefix("Main-Class:"));
    main.map_or_else(
        || said("A tool of the loader cannot be started."),
        |m| Ok(m.trim().to_owned()),
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn neoforge_and_forge_name_their_builds_after_the_game() {
        for (game, start) in [
            ("1.21", "21.0."),
            ("1.21.4", "21.4."),
            ("26.4", "26.4.0."),
            ("26.4.1", "26.4.1."),
            ("25w14craftmine", "0.25w14craftmine."),
        ] {
            assert_eq!(neoforge_prefix(game), start);
        }
        let xml = "<version>1.12.2-14.23.5.2860</version><version>1.12-14.21.1.2387</version>";
        assert_eq!(forge_builds(xml, "1.12"), ["1.12-14.21.1.2387"]);
    }

    #[test]
    fn builds_are_ordered_by_their_numbers() {
        assert!(numbers("21.4.10-beta") > numbers("21.4.9"));
        assert!(numbers("0.16.14") > numbers("0.16.9"));
    }

    #[test]
    fn what_a_processor_is_told() {
        let names = HashMap::from([("SIDE".to_owned(), "client".to_owned())]);
        let at = Path::new("lib");
        assert_eq!(fill("--side={SIDE}", &names, at).unwrap(), "--side=client");
        assert_eq!(fill("'text'", &names, at).unwrap(), "text");
        let path = fill("[a.b:c:1:x@txt]", &names, at).unwrap().replace('\\', "/");
        assert_eq!(path, "lib/a/b/c/1/c-1-x.txt");
        assert!(fill("[a:../../b:1]", &names, at).is_err());
    }
}
