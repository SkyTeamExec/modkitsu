//! The keys somebody chose for the game and its mods, brought from one instance to another.

use std::{fs, path::Path};

use serde_json::{Map, Value};

use crate::{
    Result,
    instance::Instances,
    loader::{Loader, numbers},
    said, write,
};

/// Where Amecs, a mod for keys pressed together with others, keeps those others.
const AMECS: &str = "options.amecsapi.txt";

impl Instances {
    /// Takes over every key of `from`: those of Minecraft, and those that mods have. Whatever else is in
    /// the options stays. Returns how many there are.
    pub fn copy_keys(&self, from: &str, to: &str) -> Result<usize> {
        let (source, target) = (self.get(from)?, self.get(to)?);
        let (from, to) = (self.game(from)?, self.game(to)?);
        // Any mod that registers its keys with the game has them in here too.
        let theirs = lines(&from.join("options.txt"));
        let mut keys: Vec<(String, String)> = theirs.iter().filter_map(|l| key(l)).collect();
        if keys.is_empty() {
            return said(format!(
                "{} has no keys yet. The game writes them down when it runs for the first time.",
                source.name
            ));
        }
        // Until 1.12 a key was a number, and either side would take the other for nothing.
        let old = |game: &str| matches!(numbers(game)[..], [1, minor, ..] if minor < 13);
        if old(&source.game) != old(&target.game) {
            return said(
                "Minecraft names its keys in another way since 1.13. Choose an instance on the same side of that.",
            );
        }
        // Forge and NeoForge write what is held down behind the key. Others do not know such a key, and
        // without the other one it would be a different key.
        if !matches!(target.loader, Loader::Forge | Loader::NeoForge) {
            keys.retain(|(_, value)| !value.contains(':'));
        }
        // Since 1.16 it has another name. The game skips the one that it does not know.
        let hands = keys.iter().find(|(name, _)| name == "key_key.swapHands").cloned();
        if let Some((_, value)) = hands
            && !keys.iter().any(|(name, _)| name == "key_key.swapOffhand")
        {
            keys.push(("key_key.swapOffhand".into(), value));
        }

        let mut kept = lines(&to.join("options.txt"));
        if kept.is_empty() {
            // Without it the game takes the file for one of long ago, and reads the keys wrong.
            kept.extend(theirs.iter().filter(|l| l.starts_with(b"version:")).cloned());
        }
        kept.retain(|l| key(l).is_none_or(|(name, _)| !keys.iter().any(|(n, _)| *n == name)));
        kept.extend(
            keys.iter()
                .map(|(name, value)| format!("{name}:{value}").into_bytes()),
        );

        // Read before anything is written, so that a broken file changes nothing.
        let settings = hotkeys(&from.join("config"), &to.join("config"))?;
        let mut text = kept.join(&b'\n');
        text.push(b'\n');
        fs::create_dir_all(to.join("config"))?;
        write(&to.join("options.txt"), &text)?;
        if let Ok(held) = fs::read(from.join(AMECS)) {
            write(&to.join(AMECS), &held)?;
        }
        for (name, content) in settings {
            write(
                &to.join("config").join(name),
                &serde_json::to_vec_pretty(&content)?,
            )?;
        }
        Ok(keys.len())
    }
}

/// The lines of a file as they are, as a server address in there may be in any encoding.
fn lines(path: &Path) -> Vec<Vec<u8>> {
    let all = fs::read(path).unwrap_or_default();
    all.split(|b| *b == b'\n')
        .map(|l| l.strip_suffix(b"\r").unwrap_or(l).to_vec())
        .filter(|l| !l.is_empty())
        .collect()
}

/// The name and value of a line that is about a key.
fn key(line: &[u8]) -> Option<(String, String)> {
    let (name, value) = std::str::from_utf8(line).ok()?.split_once(':')?;
    name.starts_with("key_").then(|| (name.into(), value.into()))
}

/// Litematica, MiniHUD, Tweakeroo and others with the same library keep their keys by themselves, in parts
/// of their settings that are called so. Gives the settings of the target with those parts taken over.
fn hotkeys(from: &Path, to: &Path) -> Result<Vec<(String, Map<String, Value>)>> {
    let mut all = Vec::new();
    for entry in fs::read_dir(from).into_iter().flatten().flatten() {
        let Ok(name) = entry.file_name().into_string() else {
            continue;
        };
        if !name.ends_with(".json") {
            continue;
        }
        let read = |path| {
            fs::read(path)
                .ok()
                .map(|b| serde_json::from_slice::<Map<String, Value>>(&b))
        };
        let Some(Ok(mut theirs)) = read(entry.path()) else {
            continue;
        };
        theirs.retain(|part, value| part.ends_with("Hotkeys") && value.is_object());
        if theirs.is_empty() {
            continue;
        }
        let mut ours = match read(to.join(&name)) {
            Some(Ok(ours)) => ours,
            Some(Err(_)) => return said(format!("The settings in config/{name} cannot be read.")),
            None => Map::new(),
        };
        ours.extend(theirs);
        all.push((name, ours));
    }
    Ok(all)
}
