//! What is done with instances without asking anybody: copying, going back, halving the mods to find the
//! one that breaks the game, screenshots, and moving in from other launchers.

use std::{
    fs, io,
    path::{Path, PathBuf},
    time::{SystemTime, UNIX_EPOCH},
};

use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::{
    Result,
    content::Kind,
    inside,
    instance::{Instance, Instances},
    loader::Loader,
    said,
};

/// How many restore points an instance keeps.
pub const POINTS: usize = 3;

/// What a restore point holds. Worlds are not in it: going back must not undo what was played.
const POINT: [&str; 4] = ["mods", "resourcepacks", "shaderpacks", "config"];

/// Copies a folder. Mods are linked where the disk can, as nothing ever writes into them.
fn copy(from: &Path, to: &Path, link: bool) -> io::Result<()> {
    let Ok(entries) = fs::read_dir(from) else {
        return Ok(());
    };
    fs::create_dir_all(to)?;
    for entry in entries {
        let entry = entry?;
        let (from, to) = (entry.path(), to.join(entry.file_name()));
        let kind = entry.file_type()?;
        if kind.is_dir() {
            copy(&from, &to, link)?;
        } else if kind.is_file()
            && !(link && from.extension().is_some_and(|e| e == "jar") && fs::hard_link(&from, &to).is_ok())
        {
            fs::copy(&from, &to)?;
        }
    }
    Ok(())
}

/// The state of a search for the mod that breaks the game.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Bisect {
    /// The mods that can still be it.
    pub suspects: Vec<String>,
    /// Those of them that are switched on for the try that is going on.
    pub trying: Vec<String>,
    /// All that were on when it began, to leave them as they were.
    was: Vec<String>,
    pub found: Option<String>,
}

#[derive(Clone, Debug, Serialize)]
pub struct Screenshot {
    pub name: String,
    pub taken: u64,
}

impl Instances {
    /// What a shortcut says to start this instance, so that no page of the web can: made once, then kept.
    pub fn play_key(&self, id: &str) -> Result<String> {
        self.get(id)?;
        let file = self.dir(id)?.join("shortcut.key");
        if let Ok(key) = fs::read_to_string(&file)
            && !key.is_empty()
        {
            return Ok(key);
        }
        let key = crate::loopback::random()?;
        crate::write(&file, key.as_bytes())?;
        Ok(key)
    }

    pub fn duplicate(&self, id: &str) -> Result<Instance> {
        let from = self.look(id)?;
        let taken: Vec<String> = self.list().into_iter().map(|i| i.name).collect();
        let mut name = String::new();
        for n in 2.. {
            name = format!("{} ({n})", from.name.chars().take(72).collect::<String>());
            if !taken.contains(&name) {
                break;
            }
        }
        let made = self.create(Instance {
            name,
            played: None,
            played_seconds: 0,
            server: None,
            ..from.clone()
        })?;
        let (old, new) = (self.game(id)?, self.game(&made.id)?);
        let copied = (|| {
            for entry in fs::read_dir(&old)? {
                let entry = entry?;
                let kept = entry.file_name();
                if ["logs", "crash-reports"].iter().any(|n| kept == *n) {
                    continue;
                }
                if entry.file_type()?.is_dir() {
                    copy(&entry.path(), &new.join(kept), true)?;
                } else {
                    fs::copy(entry.path(), new.join(kept))?;
                }
            }
            // What the version of the game is made of, so that it need not be asked again.
            let meta = self.dir(id)?.join("meta.json");
            if meta.is_file() {
                fs::copy(meta, self.dir(&made.id)?.join("meta.json"))?;
            }
            Ok::<_, crate::Error>(())
        })();
        if let Err(e) = copied {
            let _ = self.delete(&made.id);
            return Err(e);
        }
        self.look(&made.id)
    }

    /// Keeps the mods, packs and settings as they are now, to go back to.
    pub fn restore_point(&self, id: &str) -> Result<()> {
        let instance = self.look(id)?;
        let points = self.dir(id)?.join("restore");
        let mut at = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap_or_default()
            .as_millis() as u64;
        while points.join(at.to_string()).exists() {
            at += 1;
        }
        let part = points.join(format!("{at}.part"));
        for folder in POINT {
            copy(&self.game(id)?.join(folder), &part.join(folder), true)?;
        }
        crate::write(&part.join("instance.json"), &serde_json::to_vec(&instance)?)?;
        fs::rename(part, points.join(at.to_string()))?;
        for old in self.restore_points(id)?.into_iter().skip(POINTS) {
            fs::remove_dir_all(points.join(old.to_string()))?;
        }
        Ok(())
    }

    /// When each was made, in milliseconds; the last first.
    pub fn restore_points(&self, id: &str) -> Result<Vec<u64>> {
        let entries = fs::read_dir(self.dir(id)?.join("restore"))
            .into_iter()
            .flatten()
            .flatten();
        let mut all: Vec<u64> = entries
            .filter_map(|e| e.file_name().to_str()?.parse().ok())
            .collect();
        all.sort_by_key(|n| std::cmp::Reverse(*n));
        Ok(all)
    }

    pub fn restore(&self, id: &str, at: u64) -> Result<Instance> {
        let point = self.dir(id)?.join("restore").join(at.to_string());
        let Ok(json) = fs::read(point.join("instance.json")) else {
            return said("There is no such restore point.");
        };
        let then: Instance = serde_json::from_slice(&json)?;
        let game = self.game(id)?;
        for folder in POINT {
            match fs::remove_dir_all(game.join(folder)) {
                Err(e) if e.kind() != io::ErrorKind::NotFound => return Err(e.into()),
                _ => {}
            }
            copy(&point.join(folder), &game.join(folder), true)?;
        }
        let now = self.get(id)?;
        self.save(&Instance {
            items: then.items,
            pack: then.pack,
            game: then.game,
            loader: then.loader,
            build: then.build,
            installed: false,
            ..now
        })?;
        self.look(id)
    }

    fn bisect_file(&self, id: &str) -> Result<PathBuf> {
        Ok(self.dir(id)?.join("bisect.json"))
    }

    pub fn bisect(&self, id: &str) -> Result<Option<Bisect>> {
        match fs::read(self.bisect_file(id)?) {
            Ok(json) => Ok(Some(serde_json::from_slice(&json)?)),
            Err(e) if e.kind() == io::ErrorKind::NotFound => Ok(None),
            Err(e) => Err(e.into()),
        }
    }

    /// Switches off half of the mods that are on. shortcut: what a mod needs is not looked at, so a half
    /// can lack a library and fail for that; pick dependencies along if people are led astray by it.
    pub fn bisect_start(&self, id: &str) -> Result<Bisect> {
        self.bisect_stop(id)?;
        let was: Vec<String> = self
            .look(id)?
            .items
            .into_iter()
            .filter(|i| i.kind == Kind::Mod && i.on)
            .map(|i| i.file)
            .collect();
        if was.len() < 2 {
            return said("This needs at least two mods that are switched on.");
        }
        self.halve(
            id,
            Bisect {
                suspects: was.clone(),
                trying: Vec::new(),
                was,
                found: None,
            },
        )
    }

    pub fn bisect_answer(&self, id: &str, still_breaks: bool) -> Result<Bisect> {
        let Some(mut state) = self.bisect(id)? else {
            return said("No search is going on.");
        };
        let trying = std::mem::take(&mut state.trying);
        state.suspects.retain(|s| trying.contains(s) == still_breaks);
        self.halve(id, state)
    }

    fn halve(&self, id: &str, mut state: Bisect) -> Result<Bisect> {
        if let [one] = &state.suspects[..] {
            state.found = Some(one.clone());
            self.switch_all(id, &state.was, |_| true)?;
            let _ = fs::remove_file(self.bisect_file(id)?);
            return Ok(state);
        }
        state.trying = state.suspects[..state.suspects.len().div_ceil(2)].to_vec();
        // Written first: if this stops half way, stopping the search still puts everything back.
        crate::write(&self.bisect_file(id)?, &serde_json::to_vec(&state)?)?;
        self.switch_all(id, &state.was, |file| {
            !state.suspects.iter().any(|s| s == file) || state.trying.iter().any(|t| t == file)
        })?;
        Ok(state)
    }

    fn switch_all(&self, id: &str, files: &[String], on: impl Fn(&str) -> bool) -> Result<()> {
        for file in files {
            self.switch(id, Kind::Mod, file, on(file))?;
        }
        Ok(())
    }

    /// Puts everything back as it was before the search.
    pub fn bisect_stop(&self, id: &str) -> Result<()> {
        if let Some(state) = self.bisect(id)? {
            self.switch_all(id, &state.was, |_| true)?;
            fs::remove_file(self.bisect_file(id)?)?;
        }
        Ok(())
    }

    /// The pictures that the game took, the last first.
    pub fn screenshots(&self, id: &str) -> Result<Vec<Screenshot>> {
        let entries = fs::read_dir(self.game(id)?.join("screenshots"))
            .into_iter()
            .flatten()
            .flatten();
        let mut all: Vec<Screenshot> = entries
            .filter_map(|e| {
                let name = e.file_name().into_string().ok()?;
                let taken = e
                    .metadata()
                    .ok()?
                    .modified()
                    .ok()?
                    .duration_since(UNIX_EPOCH)
                    .ok()?
                    .as_secs();
                name.to_ascii_lowercase()
                    .ends_with(".png")
                    .then_some(Screenshot { name, taken })
            })
            .collect();
        all.sort_by(|a, b| (b.taken, &b.name).cmp(&(a.taken, &a.name)));
        Ok(all)
    }

    /// Where one of them lies.
    pub fn screenshot(&self, id: &str, name: &str) -> Result<PathBuf> {
        if name.contains(['/', '\\']) || !self.screenshots(id)?.iter().any(|s| s.name == name) {
            return said("There is no such screenshot.");
        }
        inside(&self.game(id)?.join("screenshots"), name)
    }
}

/// What another launcher says about one of its instances: its name, the game, the loader and its build, and
/// the folder of the game.
fn read(from: &Path) -> Result<(String, String, Loader, Option<String>, PathBuf)> {
    let json = |name: &str| -> Result<Option<Value>> {
        match fs::read(from.join(name)) {
            Ok(bytes) => Ok(Some(serde_json::from_slice(&bytes)?)),
            Err(e) if e.kind() == io::ErrorKind::NotFound => Ok(None),
            Err(e) => Err(e.into()),
        }
    };
    let folder = || {
        from.file_name()
            .and_then(|n| n.to_str())
            .unwrap_or("Instance")
            .to_owned()
    };
    let text = |v: &Value| v.as_str().map(str::to_owned);
    let loader = |name: &str| {
        let name = name.to_ascii_lowercase();
        // NeoForge has Forge in its name.
        [
            ("neoforge", Loader::NeoForge),
            ("forge", Loader::Forge),
            ("fabric", Loader::Fabric),
            ("quilt", Loader::Quilt),
        ]
        .into_iter()
        .find(|(part, _)| name.contains(part))
        .map(|(_, loader)| loader)
    };
    // Prism Launcher and MultiMC.
    if let Some(pack) = json("mmc-pack.json")? {
        let (mut game, mut with, mut build) = (None, Loader::Vanilla, None);
        for c in pack["components"].as_array().into_iter().flatten() {
            let uid = c["uid"].as_str().unwrap_or_default();
            if uid == "net.minecraft" {
                game = text(&c["version"]);
            } else if let Some(found) = loader(uid) {
                (with, build) = (found, text(&c["version"]));
            }
        }
        let cfg = fs::read_to_string(from.join("instance.cfg")).unwrap_or_default();
        let name = cfg
            .lines()
            .find_map(|l| l.strip_prefix("name="))
            .map(str::to_owned);
        let inner = [".minecraft", "minecraft"]
            .map(|d| from.join(d))
            .into_iter()
            .find(|d| d.is_dir());
        if let (Some(game), Some(inner)) = (game, inner) {
            return Ok((name.unwrap_or_else(folder), game, with, build, inner));
        }
    }
    // CurseForge.
    if let Some(about) = json("minecraftinstance.json")?
        && let Some(game) = text(&about["gameVersion"])
    {
        let said = about["baseModLoader"]["name"].as_str().unwrap_or_default();
        let with = loader(said).unwrap_or(Loader::Vanilla);
        // "forge-47.2.0", "fabric-0.16.9-1.21.4"
        let build = said.split('-').nth(1).map(str::to_owned);
        let name = text(&about["name"]).unwrap_or_else(folder);
        return Ok((name, game, with, build, from.to_owned()));
    }
    // GDLauncher.
    if let Some(about) = json("instance.json")?
        && let Some(game) = text(&about["game_configuration"]["version"]["release"])
    {
        let mods = &about["game_configuration"]["version"]["modloaders"][0];
        let with = mods["type"].as_str().and_then(loader).unwrap_or(Loader::Vanilla);
        let build = mods["version"]
            .as_str()
            .map(|v| v.rsplit('-').next().unwrap_or(v).to_owned());
        let name = text(&about["name"]).unwrap_or_else(folder);
        return Ok((name, game, with, build, from.join("instance")));
    }
    said("This folder holds no instance of Prism Launcher, MultiMC, CurseForge or GDLauncher.")
}

/// What of the folder of a game comes along. Logs and what the other launcher keeps for itself stay.
const BROUGHT: [&str; 9] = [
    "mods",
    "resourcepacks",
    "shaderpacks",
    "saves",
    "config",
    "defaultconfigs",
    "screenshots",
    "options.txt",
    "servers.dat",
];

/// Makes an instance out of one of another launcher. Nothing there is changed.
pub fn bring(instances: &Instances, from: &Path) -> Result<Instance> {
    let (name, game, loader, build, inner) = read(from)?;
    let made = instances.create(Instance {
        name: name.chars().filter(|c| !c.is_control()).take(80).collect(),
        game,
        loader,
        build,
        ..Instance::default()
    })?;
    let to = instances.game(&made.id)?;
    let copied = BROUGHT.iter().try_for_each(|what| {
        let from = inner.join(what);
        if from.is_file() {
            fs::copy(from, to.join(what)).map(drop)
        } else {
            copy(&from, &to.join(what), false)
        }
    });
    if let Err(e) = copied {
        let _ = instances.delete(&made.id);
        return Err(e.into());
    }
    instances.look(&made.id)
}
