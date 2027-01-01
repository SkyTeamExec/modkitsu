//! Installations of the game, each with its own worlds, mods and options.

use std::{
    fs, io,
    path::{Path, PathBuf},
    time::UNIX_EPOCH,
};

use reqwest::Client;
use serde::{Deserialize, Serialize};

use crate::{
    Result, archive,
    content::{Kind, Release, Source, Wanted, same},
    download::{self, File, Progress, Sum, sha512},
    inside, java,
    loader::{self, Loader, Setup},
    meta::{Assets, Meta, Platform, Shared},
    now, said,
    server::Home,
    versions,
};

const OFF: &str = ".disabled";

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Item {
    pub kind: Kind,
    /// Its name while it is on.
    pub file: String,
    #[serde(default = "yes")]
    pub on: bool,
    pub sha512: String,
    pub title: String,
    /// Empty for a file of the person's own.
    #[serde(default)]
    pub number: String,
    #[serde(default)]
    pub icon: String,
    #[serde(default)]
    pub published: String,
    pub source: Option<Source>,
    pub project: Option<String>,
    pub release: Option<String>,
    /// By these it is found again at another site; see `content::same`.
    #[serde(default)]
    pub marks: Vec<String>,
    /// Stays at this version: it is left out of updates.
    #[serde(default)]
    pub pinned: bool,
}

impl Item {
    /// Whether it is that project, there or at another site. The game does not start with a mod twice.
    pub fn is(&self, source: Source, project: &str, marks: &[String]) -> bool {
        self.project.as_deref() == Some(project) || (self.source != Some(source) && same(&self.marks, marks))
    }
}

fn yes() -> bool {
    true
}

/// Where a modpack came from.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Pack {
    pub source: Source,
    pub project: String,
    pub release: String,
    pub number: String,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Instance {
    #[serde(skip_deserializing)]
    pub id: String,
    pub name: String,
    /// The address of a picture, or empty.
    pub icon: String,
    /// One of the person's own that goes before it, as a data: address. It never leaves this computer.
    pub picture: String,
    pub game: String,
    pub loader: Loader,
    pub build: Option<String>,
    /// Everything it needs is here.
    pub installed: bool,
    /// In MiB; none for what the launcher thinks right.
    pub memory: Option<u32>,
    pub java_args: String,
    /// A Java of the person's own.
    pub java: Option<PathBuf>,
    pub size: Option<(u32, u32)>,
    pub created: u64,
    pub played: Option<u64>,
    pub played_seconds: u64,
    pub items: Vec<Item>,
    /// Started through GameMode or shown with MangoHud, on Linux.
    pub gamemode: bool,
    pub mangohud: bool,
    /// Instances of one group stand together on Home; empty for none.
    pub group: String,
    /// The shared instance it was copied from, or is shared as.
    pub share: Option<crate::share::Link>,
    pub pack: Option<Pack>,
    /// The server that it is for.
    pub server: Option<Home>,
}

impl Instance {
    pub fn what(&self) -> String {
        match self.loader {
            Loader::Vanilla => self.game.clone(),
            loader => format!("{loader:?} {}", self.game),
        }
    }
    pub fn memory(&self) -> u32 {
        self.memory.unwrap_or(if self.loader == Loader::Vanilla {
            2048
        } else {
            4096
        })
    }
}

/// What the person may change by hand.
#[derive(Clone, Debug, Deserialize)]
pub struct Options {
    pub name: String,
    pub memory: Option<u32>,
    pub java_args: String,
    pub java: Option<PathBuf>,
    pub size: Option<(u32, u32)>,
    pub picture: String,
    #[serde(default)]
    pub group: String,
    #[serde(default)]
    pub gamemode: bool,
    #[serde(default)]
    pub mangohud: bool,
}

/// What a dropped file was.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Dropped {
    File(Kind),
    /// The folder that it has now.
    World(String),
}

#[derive(Clone, Debug, Serialize)]
pub struct World {
    pub folder: String,
    pub played: u64,
}

#[derive(Clone)]
pub struct Instances {
    dir: PathBuf,
}

impl Instances {
    /// In the folder of the launcher.
    pub fn new(dir: &Path) -> Self {
        Self {
            dir: dir.join("instances"),
        }
    }

    pub fn dir(&self, id: &str) -> Result<PathBuf> {
        if id.contains('/') {
            return said("There is no such instance.");
        }
        inside(&self.dir, id)
    }
    pub fn game(&self, id: &str) -> Result<PathBuf> {
        Ok(self.dir(id)?.join("game"))
    }

    pub fn list(&self) -> Vec<Instance> {
        let entries = fs::read_dir(&self.dir).into_iter().flatten().flatten();
        let mut all: Vec<Instance> = entries
            .filter_map(|e| self.get(e.file_name().to_str()?).ok())
            .collect();
        all.sort_by_key(|i| std::cmp::Reverse(i.played.unwrap_or(i.created)));
        all
    }

    pub fn get(&self, id: &str) -> Result<Instance> {
        let Ok(json) = fs::read(self.dir(id)?.join("instance.json")) else {
            return said("There is no such instance.");
        };
        Ok(Instance {
            id: id.into(),
            ..serde_json::from_slice(&json)?
        })
    }

    pub fn save(&self, instance: &Instance) -> Result<()> {
        let path = self.dir(&instance.id)?.join("instance.json");
        Ok(crate::write(&path, &serde_json::to_vec_pretty(instance)?)?)
    }

    pub fn create(&self, mut instance: Instance) -> Result<Instance> {
        instance.name = name(&instance.name)?;
        let words: String = instance
            .name
            .chars()
            .map(|c| {
                if c.is_ascii_alphanumeric() {
                    c.to_ascii_lowercase()
                } else {
                    '-'
                }
            })
            .collect();
        let words: Vec<&str> = words.split('-').filter(|w| !w.is_empty()).collect();
        let mut short = words.join("-");
        short.truncate(40);
        // Also for names that mean something to Windows, or have no letter of ours.
        if short.is_empty() || inside(&self.dir, &short).is_err() {
            short = format!("instance-{short}").trim_end_matches('-').to_owned();
        }
        fs::create_dir_all(&self.dir)?;
        for n in 1.. {
            let id = if n == 1 {
                short.clone()
            } else {
                format!("{short}-{n}")
            };
            match fs::create_dir(self.dir.join(&id)) {
                Ok(()) => {
                    instance.id = id;
                    break;
                }
                Err(e) if e.kind() == io::ErrorKind::AlreadyExists => {}
                Err(e) => return Err(e.into()),
            }
        }
        instance.created = now();
        fs::create_dir_all(self.game(&instance.id)?)?;
        self.save(&instance)?;
        Ok(instance)
    }

    /// With its worlds, for good.
    pub fn delete(&self, id: &str) -> Result<()> {
        self.get(id)?;
        Ok(fs::remove_dir_all(self.dir(id)?)?)
    }

    pub fn change(&self, id: &str, options: Options) -> Result<Instance> {
        let mut instance = self.get(id)?;
        if options.memory.is_some_and(|m| !(512..=1 << 20).contains(&m)) {
            return said("The game needs at least 512 MB of memory.");
        }
        if options.java.as_ref().is_some_and(|j| !j.is_file()) {
            return said("There is no program at the address of Java.");
        }
        // The page makes it small. The first bytes of every PNG, in base64.
        if !options.picture.is_empty()
            && (options.picture.len() > 256 << 10
                || !options.picture.starts_with("data:image/png;base64,iVBORw0KGgo"))
        {
            return said("This picture cannot be used.");
        }
        if options.group.chars().count() > 40 || options.group.contains(char::is_control) {
            return said("The name of a group has at most 40 characters.");
        }
        options.group.trim().clone_into(&mut instance.group);
        instance.gamemode = options.gamemode;
        instance.mangohud = options.mangohud;
        instance.picture = options.picture;
        instance.name = name(&options.name)?;
        instance.memory = options.memory;
        options.java_args.trim().clone_into(&mut instance.java_args);
        instance.java = options.java;
        instance.size = options.size;
        self.save(&instance)?;
        Ok(instance)
    }

    /// What is in its folders, with what is known about it. Files come and go without us.
    pub fn look(&self, id: &str) -> Result<Instance> {
        let mut instance = self.get(id)?;
        let mut items = Vec::new();
        for kind in Kind::IN_INSTANCES {
            let folder = self.game(id)?.join(kind.folder());
            for entry in fs::read_dir(folder).into_iter().flatten().flatten() {
                let Ok(found) = entry.file_name().into_string() else {
                    continue;
                };
                let on = !found.ends_with(OFF);
                let file = found.trim_end_matches(OFF).to_owned();
                let extension = Path::new(&file)
                    .extension()
                    .unwrap_or_default()
                    .to_ascii_lowercase();
                let fits = if kind == Kind::Mod {
                    extension == "jar"
                } else {
                    extension == "zip"
                };
                if !fits || !entry.path().is_file() {
                    continue;
                }
                let known = instance.items.iter().find(|i| i.kind == kind && i.file == file);
                items.push(match known {
                    Some(item) => Item { on, ..item.clone() },
                    None => Item {
                        kind,
                        sha512: sha512(&entry.path())?,
                        title: file.clone(),
                        file,
                        on,
                        number: String::new(),
                        icon: String::new(),
                        published: String::new(),
                        source: None,
                        project: None,
                        release: None,
                        marks: Vec::new(),
                        pinned: false,
                    },
                });
            }
        }
        items.sort_by_cached_key(|i| (i.kind as u8, i.title.to_lowercase()));
        if items != instance.items {
            instance.items = items;
            self.save(&instance)?;
        }
        Ok(instance)
    }

    pub(crate) fn path(&self, id: &str, kind: Kind, file: &str, on: bool) -> Result<PathBuf> {
        if file.contains('/') {
            return said("There is no such file.");
        }
        let name = if on {
            file.to_owned()
        } else {
            format!("{file}{OFF}")
        };
        inside(&self.game(id)?.join(kind.folder()), &name)
    }

    pub fn switch(&self, id: &str, kind: Kind, file: &str, on: bool) -> Result<Instance> {
        let (from, to) = (self.path(id, kind, file, !on)?, self.path(id, kind, file, on)?);
        if from.exists() {
            fs::rename(from, to)?;
        }
        self.look(id)
    }

    pub fn pin(&self, id: &str, kind: Kind, file: &str, pinned: bool) -> Result<Instance> {
        let mut instance = self.look(id)?;
        for item in instance
            .items
            .iter_mut()
            .filter(|i| i.kind == kind && i.file == file)
        {
            item.pinned = pinned;
        }
        self.save(&instance)?;
        Ok(instance)
    }

    pub fn remove(&self, id: &str, kind: Kind, file: &str) -> Result<Instance> {
        for on in [true, false] {
            match fs::remove_file(self.path(id, kind, file, on)?) {
                Err(e) if e.kind() != io::ErrorKind::NotFound => return Err(e.into()),
                _ => {}
            }
        }
        self.look(id)
    }

    /// Copies a file of the person's own into an instance.
    pub fn take(&self, id: &str, kind: Kind, from: &Path) -> Result<()> {
        self.get(id)?;
        let name = from.file_name().and_then(|n| n.to_str()).unwrap_or_default();
        let wants = if kind == Kind::Mod { ".jar" } else { ".zip" };
        if !name.to_ascii_lowercase().ends_with(wants) {
            return said(format!("“{name}” is no {wants} file."));
        }
        let to = self.path(id, kind, name, true)?;
        fs::create_dir_all(to.parent().unwrap_or(&self.dir))?;
        fs::copy(from, to)?;
        Ok(())
    }

    /// Puts a file where the game looks for what is in it. It is called `name`, wherever it lies now.
    pub fn put(&self, id: &str, name: &str, from: &Path) -> Result<Dropped> {
        let lower = name.to_ascii_lowercase();
        let Some((stem, end)) = lower.rsplit_once('.').map(|(s, e)| (&name[..s.len()], e)) else {
            return said(format!("“{name}” is nothing that an instance can use."));
        };
        if !matches!(end, "jar" | "zip" | "mrpack") {
            return said(format!(
                "“{name}” is nothing that an instance can use. Drop a .jar or a .zip."
            ));
        }
        let Ok(mut zip) = archive::open(from) else {
            return said(format!("“{name}” is broken. Download it again."));
        };
        let kind = if end == "jar" {
            Kind::Mod
        } else {
            let names: Vec<String> = zip.file_names().flatten().map(Into::into).collect();
            let has = |start: &str| names.iter().any(|n| n.starts_with(start));
            // The folder of the world, or nothing if the archive has only what is in it.
            let world = names.iter().find_map(|n| {
                let folder = n.strip_suffix("level.dat")?;
                (folder.matches('/').count() == usize::from(!folder.is_empty())).then_some(folder)
            });
            if has("modrinth.index.json") || has("modkitsu.modpack.json") {
                return said(format!(
                    "“{name}” is a modpack, which becomes an instance of its own. Drop it on Home."
                ));
            } else if let Some(folder) = world {
                return self.settle(id, &mut zip, folder, stem);
            } else if has("shaders/") {
                Kind::Shader
            } else if has("pack.mcmeta") && has("assets/") {
                Kind::ResourcePack
            } else if has("pack.mcmeta") {
                return said(format!(
                    "“{name}” is a data pack. It belongs into the folder “datapacks” of a world."
                ));
            } else {
                return said(format!(
                    "“{name}” has neither a resource pack, nor shaders, nor a world in it."
                ));
            }
        };
        self.get(id)?;
        let to = self.path(id, kind, name, true)?;
        fs::create_dir_all(to.parent().unwrap_or(&self.dir))?;
        fs::copy(from, to)?;
        Ok(Dropped::File(kind))
    }

    /// Unpacks a world beside those that are there.
    fn settle(&self, id: &str, zip: &mut archive::Archive, folder: &str, stem: &str) -> Result<Dropped> {
        let saves = self.game(id)?.join("saves");
        let name = if folder.is_empty() {
            stem
        } else {
            folder.trim_end_matches('/')
        };
        inside(&saves, name)?;
        let free = (1..).map(|n| {
            if n == 1 {
                name.to_owned()
            } else {
                format!("{name} ({n})")
            }
        });
        let name = free
            .into_iter()
            .find(|n| !saves.join(n).exists())
            .unwrap_or_default();
        let to = saves.join(&name);
        let done = archive::unpack(zip, &to, |n| n.strip_prefix(folder).map(str::to_owned));
        if done.is_err() {
            let _ = fs::remove_dir_all(&to);
        }
        done.map(|()| Dropped::World(name))
    }

    /// Puts releases into an instance. Another release of the same project makes room, but only
    /// once all new files are here, and stays switched off if it was.
    pub async fn add(
        &self,
        client: &Client,
        id: &str,
        mut wanted: Vec<Wanted>,
        progress: &Progress,
    ) -> Result<Instance> {
        progress.at("Downloading");
        let instance = self.look(id)?;
        let work = self.dir(id)?.join("incoming");
        let (mut files, mut moves) = (Vec::new(), Vec::new());
        for want in &wanted {
            let file = &want.release.file;
            let known = !file.sha512.is_empty();
            let arrives = work.join(if known { &file.sha512 } else { &file.sha1 });
            let old = instance
                .items
                .iter()
                .find(|i| i.is(want.release.source, &want.release.project, &want.marks));
            let to = self.path(id, want.kind, &file.name, old.is_none_or(|o| o.on))?;
            if !known || !self.borrow(&file.sha512, &arrives) {
                files.push(File {
                    url: file.url.clone(),
                    path: arrives.clone(),
                    sum: file.sum(),
                    size: Some(file.size).filter(|s| *s > 0),
                    executable: false,
                });
            }
            moves.push((arrives, to, old));
        }
        download::fetch(client, files, progress).await?;
        for (want, (arrives, ..)) in wanted.iter_mut().zip(&moves) {
            if want.release.file.sha512.is_empty() {
                want.release.file.sha512 = sha512(arrives)?;
            }
        }
        for (arrives, to, old) in moves {
            if let Some(old) = old {
                let _ = fs::remove_file(self.path(id, old.kind, &old.file, old.on)?);
            }
            if let Some(dir) = to.parent() {
                fs::create_dir_all(dir)?;
            }
            fs::rename(arrives, to)?;
        }
        let _ = fs::remove_dir(work);
        self.know(id, wanted)?;
        self.look(id)
    }

    /// Writes down what files in its folders are.
    pub fn know(&self, id: &str, wanted: Vec<Wanted>) -> Result<()> {
        let mut instance = self.get(id)?;
        for Wanted {
            kind,
            title,
            icon,
            marks,
            release,
        } in wanted
        {
            let Release {
                source,
                project,
                number,
                published,
                file,
                id: release,
                ..
            } = release;
            instance
                .items
                .retain(|i| !i.is(source, &project, &marks) && (i.kind, &i.file) != (kind, &file.name));
            instance.items.push(Item {
                kind,
                file: file.name,
                on: true,
                sha512: file.sha512,
                title,
                number,
                icon,
                published,
                source: Some(source),
                project: Some(project),
                release: Some(release),
                marks,
                pinned: false,
            });
        }
        self.save(&instance)
    }

    /// The same file from another instance, so that it is not downloaded twice. On most disks of
    /// macOS and some of Linux and Windows the copy takes no room.
    fn borrow(&self, sum: &str, to: &Path) -> bool {
        let found = self.list().into_iter().find_map(|i| {
            let item = i.items.iter().find(|item| item.sha512 == sum)?;
            let path = [true, false]
                .iter()
                .filter_map(|on| self.path(&i.id, item.kind, &item.file, *on).ok());
            path.into_iter().find(|p| p.is_file())
        });
        let Some(from) = found else { return false };
        let _ = to.parent().map(fs::create_dir_all);
        // It may have been changed since.
        let right = fs::copy(from, to).is_ok() && sha512(to).is_ok_and(|s| s == sum);
        if !right {
            let _ = fs::remove_file(to);
        }
        right
    }

    pub fn worlds(&self, id: &str) -> Result<Vec<World>> {
        let saves = fs::read_dir(self.game(id)?.join("saves"))
            .into_iter()
            .flatten()
            .flatten();
        let mut worlds: Vec<World> = saves
            .filter_map(|e| {
                let level = fs::metadata(e.path().join("level.dat")).ok()?;
                let played = level.modified().ok()?.duration_since(UNIX_EPOCH).ok()?.as_secs();
                Some(World {
                    folder: e.file_name().into_string().ok()?,
                    played,
                })
            })
            .collect();
        worlds.sort_by_key(|w| std::cmp::Reverse(w.played));
        Ok(worlds)
    }

    /// Copies all worlds into one archive, and returns it. None if there are no worlds.
    pub fn back_up(&self, id: &str) -> Result<Option<PathBuf>> {
        let game = self.game(id)?;
        if self.worlds(id)?.is_empty() {
            return Ok(None);
        }
        let to = self.dir(id)?.join("backups");
        fs::create_dir_all(&to)?;
        let path = to.join(format!("worlds-{}.zip", now()));
        let part = path.with_extension("part");
        let mut zip = zip::ZipWriter::new(fs::File::create(&part)?);
        crate::pack::add_folder(&mut zip, &game, "saves", "", &|_| true)?;
        zip.finish()?;
        fs::rename(part, &path)?;
        Ok(Some(path))
    }

    /// Changes the version of the game or of the loader. The worlds are copied first, as the game
    /// does not go back to an older version of them.
    pub fn move_to(&self, id: &str, game: String, loader: Loader, build: Option<String>) -> Result<Instance> {
        let mut instance = self.get(id)?;
        if instance.game != game {
            self.back_up(id)?;
        }
        (instance.game, instance.loader, instance.build) = (game, loader, build);
        instance.installed = false;
        self.save(&instance)?;
        Ok(instance)
    }

    fn meta_file(&self, id: &str) -> Result<PathBuf> {
        Ok(self.dir(id)?.join("meta.json"))
    }
    pub fn meta(&self, id: &str) -> Result<Meta> {
        Ok(serde_json::from_slice(&fs::read(self.meta_file(id)?)?)?)
    }

    pub fn log_file(&self, id: &str) -> Result<PathBuf> {
        Ok(self.game(id)?.join("logs").join("launcher.log"))
    }

    /// The names of its logs and crash reports, newest first.
    pub fn logs(&self, id: &str) -> Result<Vec<String>> {
        let game = self.game(id)?;
        let mut all = Vec::new();
        for folder in ["logs", "crash-reports"] {
            for entry in fs::read_dir(game.join(folder)).into_iter().flatten().flatten() {
                let (Ok(name), Ok(about)) = (entry.file_name().into_string(), entry.metadata()) else {
                    continue;
                };
                if name.ends_with(".log") || name.ends_with(".txt") {
                    all.push((about.modified()?, format!("{folder}/{name}")));
                }
            }
        }
        all.sort_by(|a, b| b.cmp(a));
        Ok(all.into_iter().map(|(_, name)| name).collect())
    }

    /// The end of a log, without what somebody could sign in with.
    pub fn log(&self, id: &str, name: &str) -> Result<String> {
        use std::io::{Read, Seek, SeekFrom};
        if !self.logs(id)?.iter().any(|n| n == name) {
            return said("There is no such log.");
        }
        let mut file = fs::File::open(inside(&self.game(id)?, name)?)?;
        let size = file.metadata()?.len();
        file.seek(SeekFrom::Start(size.saturating_sub(512 << 10)))?;
        let mut bytes = Vec::new();
        file.read_to_end(&mut bytes)?;
        Ok(crate::launch::without_tokens(&String::from_utf8_lossy(&bytes)))
    }
}

/// Words between spaces; quotes hold together what belongs together, such as a folder.
pub fn split(line: &str) -> Vec<String> {
    let (mut all, mut word, mut quote) = (Vec::new(), None::<String>, None);
    for c in line.chars() {
        match (quote, c) {
            (Some(q), c) if c == q => quote = None,
            (None, '"' | '\'') => {
                quote = Some(c);
                word.get_or_insert_default();
            }
            (None, c) if c.is_whitespace() => all.extend(word.take()),
            (_, c) => word.get_or_insert_default().push(c),
        }
    }
    all.extend(word);
    all
}

fn name(name: &str) -> Result<String> {
    let name = name.trim();
    if name.is_empty() || name.chars().count() > 80 || name.contains(char::is_control) {
        return said("The name needs 1 to 80 characters.");
    }
    Ok(name.to_owned())
}

pub struct Installer<'a> {
    pub client: &'a Client,
    /// The folder of the launcher.
    pub dir: &'a Path,
    pub instances: &'a Instances,
    pub progress: &'a Progress,
}

impl Installer<'_> {
    /// Fetches all that an instance needs to start. `repair` looks into every file that is there.
    pub async fn install(&self, id: &str, repair: bool) -> Result<Instance> {
        let Self {
            client,
            dir,
            instances,
            progress,
        } = *self;
        let mut instance = instances.get(id)?;
        let (shared, platform) = (Shared::of(dir), Platform::here());
        progress.at("Reading about the version");
        let list = versions::list(client, versions::MANIFEST, dir).await?;
        let Some(version) = list.versions.iter().find(|v| v.id == instance.game) else {
            return said(format!("Mojang has no version {}.", instance.game));
        };
        let game = versions::meta(client, dir, version).await?;
        let mut files = game.files(&shared, platform)?;
        if let Some(index) = &game.asset_index {
            let path = inside(&shared.assets, &format!("indexes/{}.json", index.id))?;
            let file = File {
                url: index.url.clone(),
                path: path.clone(),
                sum: Some(Sum::Sha1(index.sha1.clone())),
                size: Some(index.size),
                executable: false,
            };
            // It grows between versions that share it.
            if !file.matches()? {
                let _ = fs::remove_file(&path);
            }
            download::fetch(client, vec![file], progress).await?;
            files.extend(serde_json::from_slice::<Assets>(&fs::read(path)?)?.files(&shared)?);
        }
        if repair {
            progress.at("Checking the files");
            drop_broken(&files)?;
        }
        progress.at("Downloading the game");
        // Side by side: Java is many files from another server.
        let java = java::get(client, dir, &game, platform, progress);
        let (java, ()) = futures_util::future::try_join(
            async {
                if instance.java.is_some() {
                    Ok(None)
                } else {
                    java.await.map(Some)
                }
            },
            download::fetch(client, files, progress),
        )
        .await?;
        let java = instance.java.clone().or(java).unwrap_or_default();
        let mut meta = game;
        if instance.loader != Loader::Vanilla {
            progress.at("Reading about the loader");
            if instance.build.is_none() {
                let builds = loader::builds(client, instance.loader, &instance.game).await?;
                let best = builds.iter().find(|b| b.stable).or(builds.first());
                let Some(best) = best else {
                    return said(format!(
                        "{:?} has no build for {}.",
                        instance.loader, instance.game
                    ));
                };
                instance.build = Some(best.version.clone());
            }
            let setup = Setup {
                client,
                dir,
                shared: &shared,
                platform,
                java: &java,
                progress,
            };
            meta = loader::install(
                &setup,
                meta,
                instance.loader,
                instance.build.as_deref().unwrap_or_default(),
            )
            .await?;
            let mut files = meta.files(&shared, platform)?;
            // Those without an address were just made on this computer.
            files.retain(|f| !f.url.is_empty());
            if repair {
                drop_broken(&files)?;
            }
            progress.at("Downloading the loader");
            download::fetch(client, files, progress).await?;
        }
        crate::write(&instances.meta_file(id)?, &serde_json::to_vec(&meta)?)?;
        // The person may have changed something in the meantime.
        let build = instance.build;
        instance = instances.get(id)?;
        (instance.build, instance.installed) = (build, true);
        instances.save(&instance)?;
        Ok(instance)
    }

    /// Java for an instance that is installed. Only asks the network if it is missing.
    pub async fn java(&self, instance: &Instance, meta: &Meta) -> Result<PathBuf> {
        match &instance.java {
            Some(java) => Ok(java.clone()),
            None => java::get(self.client, self.dir, meta, Platform::here(), self.progress).await,
        }
    }
}

fn drop_broken(files: &[File]) -> Result<()> {
    for file in files {
        if file.path.exists() && !file.matches()? {
            fs::remove_file(&file.path)?;
        }
    }
    Ok(())
}
