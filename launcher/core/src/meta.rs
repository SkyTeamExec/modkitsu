//! The files that describe a version: Mojang's, and those of the loaders on top of them.

use std::{
    collections::{BTreeMap, HashMap, HashSet},
    path::{Path, PathBuf},
};

use serde::{Deserialize, Serialize};

use crate::{
    Result,
    download::{File, Sum},
    inside, said,
};

pub const LIBRARIES: &str = "https://libraries.minecraft.net/";
const ASSETS: &str = "https://resources.download.minecraft.net/";

/// The computer in Mojang's words.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Platform {
    /// `windows`, `osx` or `linux`.
    pub os: &'static str,
    /// `x86`, `x86_64` or `arm64`.
    pub arch: &'static str,
}

impl Platform {
    pub const fn here() -> Self {
        let os = if cfg!(windows) {
            "windows"
        } else if cfg!(target_os = "macos") {
            "osx"
        } else {
            "linux"
        };
        let arch = if cfg!(target_arch = "aarch64") {
            "arm64"
        } else if cfg!(target_arch = "x86") {
            "x86"
        } else {
            "x86_64"
        };
        Self { os, arch }
    }
    pub fn separator(self) -> &'static str {
        if self.os == "windows" { ";" } else { ":" }
    }
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Os {
    pub name: Option<String>,
    pub arch: Option<String>,
    pub version: Option<String>,
    #[serde(rename = "versionRange")]
    pub range: Option<Range>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Range {
    pub min: Option<String>,
    pub max: Option<String>,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Rule {
    pub action: String,
    pub os: Option<Os>,
    #[serde(default)]
    pub features: BTreeMap<String, bool>,
}

impl Rule {
    fn fits(&self, platform: Platform, features: &[&str]) -> bool {
        let os = self.os.as_ref().is_none_or(|os| {
            os.name.as_deref().is_none_or(|n| n == platform.os)
                && os.arch.as_deref().is_none_or(|a| a == platform.arch)
                // Mojang only asks for Windows 10, which 11 calls itself too, and for the Mac OS X 10.5
                // of 2007. shortcut: neither older system runs this launcher, read it if a new one is asked for
                && os.version.as_deref().is_none_or(|v| v.starts_with("^10\\.") && platform.os == "windows")
                && os.range.as_ref().is_none_or(|r| r.max.is_none())
        });
        os && self
            .features
            .iter()
            .all(|(name, want)| features.contains(&name.as_str()) == *want)
    }
}

/// The last rule that fits decides; without rules everything is allowed.
pub fn allowed(rules: &[Rule], platform: Platform, features: &[&str]) -> bool {
    let last = rules.iter().rfind(|r| r.fits(platform, features));
    last.map_or(rules.is_empty(), |r| r.action == "allow")
}

#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(untagged)]
pub enum Words {
    One(String),
    Many(Vec<String>),
}

#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(untagged)]
pub enum Argument {
    Plain(String),
    Ruled {
        #[serde(default)]
        rules: Vec<Rule>,
        value: Words,
    },
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Arguments {
    pub game: Vec<Argument>,
    pub jvm: Vec<Argument>,
    /// What Mojang's launcher adds unless somebody writes their own.
    #[serde(rename = "default-user-jvm")]
    pub usual: Vec<Argument>,
}

fn words(arguments: &[Argument], platform: Platform, features: &[&str]) -> Vec<String> {
    let mut all = Vec::new();
    for argument in arguments {
        match argument {
            Argument::Plain(word) => all.push(word.clone()),
            Argument::Ruled { rules, value } if allowed(rules, platform, features) => match value {
                Words::One(word) => all.push(word.clone()),
                Words::Many(words) => all.extend_from_slice(words),
            },
            Argument::Ruled { .. } => {}
        }
    }
    all
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Artifact {
    pub path: Option<String>,
    pub url: String,
    pub sha1: Option<String>,
    pub size: Option<u64>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Downloads {
    pub artifact: Option<Artifact>,
    pub classifiers: HashMap<String, Artifact>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Extract {
    pub exclude: Vec<String>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Library {
    pub name: String,
    pub downloads: Option<Downloads>,
    pub rules: Vec<Rule>,
    pub natives: Option<HashMap<String, String>>,
    pub extract: Extract,
    /// Of Fabric, Quilt and old Forge, which name a Maven repository instead.
    pub url: Option<String>,
    pub sha1: Option<String>,
    pub checksums: Vec<String>,
    pub clientreq: Option<bool>,
}

/// Where Maven keeps `group:name:version[:classifier][@extension]`.
pub fn maven(name: &str) -> Result<String> {
    let (name, extension) = name.split_once('@').unwrap_or((name, "jar"));
    let parts: Vec<&str> = name.split(':').collect();
    let (group, id, version, classifier) = match parts[..] {
        [group, id, version] => (group, id, version, String::new()),
        [group, id, version, classifier] => (group, id, version, format!("-{classifier}")),
        _ => return said(format!("“{name}” is no name of a library")),
    };
    let group = group.replace('.', "/");
    Ok(format!(
        "{group}/{id}/{version}/{id}-{version}{classifier}.{extension}"
    ))
}

impl Library {
    /// The same library in another version has the same key.
    fn key(&self) -> String {
        let parts: Vec<&str> = self.name.split(':').collect();
        let classifier = parts.get(3).copied().unwrap_or_default();
        // Its natives are a second entry of the same name.
        let natives = self.natives.is_some();
        format!(
            "{}:{}:{classifier}:{natives}",
            parts[0],
            parts.get(1).copied().unwrap_or_default()
        )
    }

    fn address(&self, name: &str) -> Result<String> {
        let base = self.url.as_deref().unwrap_or(LIBRARIES);
        let base = base.replacen("http://", "https://", 1);
        let slash = if base.ends_with('/') { "" } else { "/" };
        Ok(format!("{base}{slash}{}", maven(name)?))
    }

    /// The file for the classpath, if it has one.
    pub fn jar(&self, libraries: &Path) -> Result<Option<File>> {
        let artifact = match &self.downloads {
            Some(downloads) => match &downloads.artifact {
                Some(artifact) => artifact.clone(),
                None => return Ok(None),
            },
            None if self.natives.is_some() => return Ok(None),
            None => Artifact {
                url: self.address(&self.name)?,
                sha1: self.sha1.clone().or_else(|| self.checksums.first().cloned()),
                ..Artifact::default()
            },
        };
        let path = match &artifact.path {
            Some(path) => path.clone(),
            None => maven(&self.name)?,
        };
        file(&artifact, inside(libraries, &path)?).map(Some)
    }

    /// The archive with its natives, which are unpacked for the game.
    pub fn natives(&self, libraries: &Path, platform: Platform) -> Result<Option<File>> {
        let Some(name) = self.natives.as_ref().and_then(|n| n.get(platform.os)) else {
            return Ok(None);
        };
        let name = name.replace("${arch}", if platform.arch == "x86" { "32" } else { "64" });
        let full = format!("{}:{name}", self.name);
        let artifact = match &self.downloads {
            Some(downloads) => match downloads.classifiers.get(&name) {
                Some(artifact) => artifact.clone(),
                None => return Ok(None),
            },
            None => Artifact {
                url: self.address(&full)?,
                ..Artifact::default()
            },
        };
        let path = match &artifact.path {
            Some(path) => path.clone(),
            None => maven(&full)?,
        };
        file(&artifact, inside(libraries, &path)?).map(Some)
    }
}

fn file(artifact: &Artifact, path: PathBuf) -> Result<File> {
    Ok(File {
        url: artifact.url.clone(),
        path,
        sum: artifact.sha1.clone().filter(|s| !s.is_empty()).map(Sum::Sha1),
        size: artifact.size.filter(|s| *s > 0),
        executable: false,
    })
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct AssetIndex {
    pub id: String,
    pub sha1: String,
    pub size: u64,
    pub url: String,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct JavaVersion {
    pub component: String,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct LogFile {
    pub id: String,
    pub sha1: String,
    pub size: u64,
    pub url: String,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct ClientLog {
    pub argument: String,
    pub file: LogFile,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Logging {
    pub client: Option<ClientLog>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct Meta {
    pub id: String,
    #[serde(rename = "type")]
    pub kind: String,
    pub main_class: String,
    pub minecraft_arguments: Option<String>,
    pub arguments: Option<Arguments>,
    pub libraries: Vec<Library>,
    pub asset_index: Option<AssetIndex>,
    pub downloads: HashMap<String, Artifact>,
    pub java_version: Option<JavaVersion>,
    pub logging: Option<Logging>,
}

/// Where the parts that all instances share are kept.
#[derive(Clone, Debug)]
pub struct Shared {
    pub libraries: PathBuf,
    pub assets: PathBuf,
    pub versions: PathBuf,
}

impl Shared {
    pub fn of(dir: &Path) -> Self {
        Self {
            libraries: dir.join("libraries"),
            assets: dir.join("assets"),
            versions: dir.join("versions"),
        }
    }
}

impl Meta {
    /// Puts a loader's description on this one of the game. The version keeps its name: it is
    /// what the file of the game is called, by which Forge finds it on the classpath.
    pub fn with(mut self, mut loader: Self, platform: Platform) -> Self {
        // Old Forge names libraries of the game again, without where they are and their sums.
        for library in loader.libraries.iter_mut().filter(|l| l.downloads.is_none()) {
            let same = |l: &&Library| {
                l.name == library.name && l.key() == library.key() && allowed(&l.rules, platform, &[])
            };
            if let Some(known) = self.libraries.iter().find(same) {
                library.clone_from(known);
            }
        }
        let own: HashSet<String> = loader.libraries.iter().map(Library::key).collect();
        self.libraries
            .retain(|l| allowed(&l.rules, platform, &[]) && !own.contains(&l.key()));
        let mut libraries = loader.libraries;
        libraries.append(&mut self.libraries);
        self.libraries = libraries;
        if !loader.main_class.is_empty() {
            self.main_class = loader.main_class;
        }
        if loader.minecraft_arguments.is_some() {
            self.minecraft_arguments = loader.minecraft_arguments;
        }
        if let Some(more) = loader.arguments {
            let all = self.arguments.get_or_insert_default();
            all.game.extend(more.game);
            all.jvm.extend(more.jvm);
        }
        self
    }

    fn used(&self, platform: Platform) -> impl Iterator<Item = &Library> {
        let fits = move |l: &&Library| l.clientreq != Some(false) && allowed(&l.rules, platform, &[]);
        self.libraries.iter().filter(fits)
    }

    /// The file of the game itself.
    pub fn client(&self, shared: &Shared) -> Result<File> {
        let Some(client) = self.downloads.get("client") else {
            return said(format!("Mojang offers no download of {}.", self.id));
        };
        file(
            client,
            inside(&shared.versions, &format!("{0}/{0}.jar", self.id))?,
        )
    }

    pub fn log(&self, shared: &Shared) -> Result<Option<(String, File)>> {
        let Some(log) = self.logging.as_ref().and_then(|l| l.client.as_ref()) else {
            return Ok(None);
        };
        let artifact = Artifact {
            path: None,
            url: log.file.url.clone(),
            sha1: Some(log.file.sha1.clone()),
            size: Some(log.file.size),
        };
        let path = inside(&shared.assets, &format!("log_configs/{}", log.file.id))?;
        Ok(Some((log.argument.clone(), file(&artifact, path)?)))
    }

    /// Everything but the assets and Java.
    pub fn files(&self, shared: &Shared, platform: Platform) -> Result<Vec<File>> {
        let mut all = vec![self.client(shared)?];
        for library in self.used(platform) {
            all.extend(library.jar(&shared.libraries)?);
            all.extend(library.natives(&shared.libraries, platform)?);
        }
        all.extend(self.log(shared)?.map(|(_, file)| file));
        Ok(all)
    }

    pub fn classpath(&self, shared: &Shared, platform: Platform) -> Result<Vec<PathBuf>> {
        let mut all = Vec::new();
        for library in self.used(platform) {
            all.extend(library.jar(&shared.libraries)?.map(|f| f.path));
        }
        all.push(self.client(shared)?.path);
        // Java refuses to start when a module is there twice.
        let mut seen = HashSet::new();
        all.retain(|p| seen.insert(p.clone()));
        Ok(all)
    }

    /// Archives of natives, each with what is not to be unpacked.
    pub fn natives(&self, shared: &Shared, platform: Platform) -> Result<Vec<(PathBuf, &[String])>> {
        let mut all = Vec::new();
        for library in self.used(platform) {
            let archive = library.natives(&shared.libraries, platform)?;
            all.extend(archive.map(|f| (f.path, library.extract.exclude.as_slice())));
        }
        Ok(all)
    }

    /// Mojang's name for the Java it needs. The oldest versions name none.
    pub fn java(&self) -> &str {
        self.java_version.as_ref().map_or("jre-legacy", |j| &j.component)
    }

    /// Whether its natives run on ARM without translation.
    pub fn for_arm(&self, platform: Platform) -> bool {
        let suffix = if platform.os == "osx" {
            "natives-macos-arm64"
        } else {
            "natives-windows-arm64"
        };
        self.libraries.iter().any(|l| l.name.ends_with(suffix))
    }

    /// Java's arguments and the game's, still with their `${placeholders}`.
    pub fn arguments(
        &self,
        platform: Platform,
        features: &[&str],
        usual: bool,
    ) -> (Vec<String>, Vec<String>) {
        let given = self.arguments.clone().unwrap_or_default();
        let mut java = if usual {
            words(&given.usual, platform, features)
        } else {
            Vec::new()
        };
        if self.minecraft_arguments.is_some() {
            java.push("-Djava.library.path=${natives_directory}".into());
        }
        java.extend(words(&given.jvm, platform, features));
        if self.minecraft_arguments.is_some() {
            java.extend(["-cp".into(), "${classpath}".into()]);
        }
        let old = self.minecraft_arguments.iter().flat_map(|a| a.split_whitespace());
        let mut game: Vec<String> = old.map(str::to_owned).collect();
        if self.minecraft_arguments.is_some() {
            if features.contains(&"is_demo_user") {
                game.push("--demo".into());
            }
            if features.contains(&"has_custom_resolution") {
                game.extend(
                    [
                        "--width",
                        "${resolution_width}",
                        "--height",
                        "${resolution_height}",
                    ]
                    .map(Into::into),
                );
            }
        }
        game.extend(words(&given.game, platform, features));
        (java, game)
    }
}

#[derive(Debug, Deserialize)]
pub struct Asset {
    pub hash: String,
    pub size: u64,
}

#[derive(Debug, Deserialize)]
pub struct Assets {
    pub objects: HashMap<String, Asset>,
    /// The old ones look for sounds by name: in a folder of their own, or in that of the game.
    #[serde(default, rename = "virtual")]
    pub named: bool,
    #[serde(default)]
    pub map_to_resources: bool,
}

impl Assets {
    pub fn files(&self, shared: &Shared) -> Result<Vec<File>> {
        self.objects
            .values()
            .map(|asset| {
                let path = asset.path()?;
                Ok(File {
                    url: format!("{ASSETS}{path}"),
                    path: inside(&shared.assets, &format!("objects/{path}"))?,
                    sum: Some(Sum::Sha1(asset.hash.clone())),
                    size: Some(asset.size),
                    executable: false,
                })
            })
            .collect()
    }

    /// Puts copies under their names into a folder.
    pub fn unfold(&self, shared: &Shared, to: &Path) -> Result<()> {
        for (name, asset) in &self.objects {
            let path = inside(to, name)?;
            if std::fs::metadata(&path).is_ok_and(|m| m.len() == asset.size) {
                continue;
            }
            if let Some(dir) = path.parent() {
                std::fs::create_dir_all(dir)?;
            }
            std::fs::copy(
                inside(&shared.assets, &format!("objects/{}", asset.path()?))?,
                path,
            )?;
        }
        Ok(())
    }
}

impl Asset {
    fn path(&self) -> Result<String> {
        match self.hash.get(..2) {
            Some(start) => Ok(format!("{start}/{}", self.hash)),
            None => said("Mojang's list of assets cannot be read."),
        }
    }
}
