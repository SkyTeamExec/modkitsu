//! Starting the game.

use std::{
    collections::HashMap,
    fs,
    path::{Path, PathBuf},
    process::Stdio,
};

use crate::{
    Result, archive,
    auth::{Kind, Player},
    meta::{Assets, Meta, Platform, Shared},
    said,
};

/// CREATE_NO_WINDOW
#[cfg(windows)]
pub(crate) const NO_CONSOLE: u32 = 0x0800_0000;

pub struct Launch<'a> {
    pub meta: &'a Meta,
    pub shared: &'a Shared,
    pub platform: Platform,
    pub java: &'a Path,
    /// The folder of the game, with its worlds and mods.
    pub game: &'a Path,
    /// Where natives are unpacked, of this instance only.
    pub natives: &'a Path,
    pub memory: u32,
    /// Of the person. Empty means what Mojang's launcher would add.
    pub java_args: &'a [String],
    pub size: Option<(u32, u32)>,
    /// A world to open at once.
    pub world: Option<&'a str>,
}

/// Who plays, as the game wants to hear it.
#[derive(Clone, Debug)]
pub struct Session {
    pub name: String,
    pub uuid: String,
    pub token: String,
    /// `msa` for Microsoft, `legacy` for an offline account, as other launchers tell the game.
    pub user_type: &'static str,
    /// Mojang's own demo, which needs no licence.
    pub demo: bool,
}

impl From<&Player> for Session {
    fn from(player: &Player) -> Self {
        Self {
            name: player.account.name.clone(),
            uuid: player.account.uuid.clone(),
            token: player.token.clone(),
            user_type: match player.account.kind {
                Kind::Microsoft => "msa",
                Kind::Offline => "legacy",
            },
            demo: false,
        }
    }
}

impl Launch<'_> {
    fn assets(&self) -> Result<Option<Assets>> {
        let Some(index) = &self.meta.asset_index else {
            return Ok(None);
        };
        let path = self
            .shared
            .assets
            .join("indexes")
            .join(format!("{}.json", index.id));
        Ok(Some(serde_json::from_slice(&fs::read(path)?)?))
    }

    /// The program and all it is told.
    pub fn command(&self, who: &Session) -> Result<Vec<String>> {
        let index = self.meta.asset_index.as_ref().map_or("legacy", |i| i.id.as_str());
        let text = |path: &Path| path.to_string_lossy().into_owned();
        let classpath = self.meta.classpath(self.shared, self.platform)?;
        let classpath: Vec<String> = classpath.iter().map(|p| text(p)).collect();
        let (width, height) = self.size.unwrap_or((854, 480));
        let named = self.shared.assets.join("virtual").join(index);
        let mut values = HashMap::from([
            ("auth_player_name", who.name.clone()),
            ("auth_uuid", who.uuid.clone()),
            ("auth_access_token", who.token.clone()),
            ("auth_session", format!("token:{}:{}", who.token, who.uuid)),
            ("auth_xuid", String::new()),
            ("clientid", String::new()),
            ("user_type", who.user_type.into()),
            ("user_properties", "{}".into()),
            ("version_name", self.meta.id.clone()),
            ("version_type", self.meta.kind.clone()),
            ("game_directory", text(self.game)),
            ("assets_root", text(&self.shared.assets)),
            ("game_assets", text(&named)),
            ("assets_index_name", index.to_owned()),
            ("natives_directory", text(self.natives)),
            ("library_directory", text(&self.shared.libraries)),
            ("classpath_separator", self.platform.separator().into()),
            ("classpath", classpath.join(self.platform.separator())),
            ("launcher_name", "ModKitsu".into()),
            ("launcher_version", env!("CARGO_PKG_VERSION").into()),
            ("resolution_width", width.to_string()),
            ("resolution_height", height.to_string()),
        ]);
        let mut features = Vec::new();
        if who.demo {
            features.push("is_demo_user");
        }
        if self.size.is_some() {
            features.push("has_custom_resolution");
        }
        if let Some(world) = self.world {
            features.push("is_quick_play_singleplayer");
            values.insert("quickPlaySingleplayer", world.into());
        }
        let (java, game) = self
            .meta
            .arguments(self.platform, &features, self.java_args.is_empty());
        let fill = |word: String| fill(&word, &values);
        let mut all = vec![text(self.java), format!("-Xmx{}M", self.memory)];
        all.extend(self.java_args.iter().cloned());
        all.extend(java.into_iter().map(fill));
        if let Some((argument, file)) = self.meta.log(self.shared)? {
            // Also closes the hole of 2021 in Log4j for the versions that had it.
            all.push(argument.replace("${path}", &text(&file.path)));
        }
        all.push(self.meta.main_class.clone());
        all.extend(game.into_iter().map(fill));
        Ok(all)
    }

    /// Starts the game. It goes on when the launcher closes.
    pub fn start(&self, who: &Session, log: PathBuf) -> Result<tokio::process::Child> {
        fs::create_dir_all(self.game)?;
        if self.natives.exists() {
            fs::remove_dir_all(self.natives)?;
        }
        // Newer versions unpack theirs themselves, each into a folder that has to be there.
        for part in ["java", "jna", "lwjgl", "netty"] {
            fs::create_dir_all(self.natives.join(part))?;
        }
        for (jar, exclude) in self.meta.natives(self.shared, self.platform)? {
            archive::unpack(&mut archive::open(&jar)?, self.natives, |name| {
                let skip =
                    name.starts_with("META-INF/") || exclude.iter().any(|e| name.starts_with(e.as_str()));
                (!skip).then(|| name.to_owned())
            })?;
        }
        if let Some(assets) = self.assets()? {
            if assets.map_to_resources {
                assets.unfold(self.shared, &self.game.join("resources"))?;
            }
            if assets.named || assets.map_to_resources {
                let index = self.meta.asset_index.as_ref().map_or("legacy", |i| i.id.as_str());
                assets.unfold(self.shared, &self.shared.assets.join("virtual").join(index))?;
            }
        }
        let words = self.command(who)?;
        if let Some(dir) = log.parent() {
            fs::create_dir_all(dir)?;
        }
        let out = fs::File::create(log)?;
        let mut command = tokio::process::Command::new(&words[0]);
        command
            .args(&words[1..])
            .current_dir(self.game)
            .stdin(Stdio::null())
            .stdout(out.try_clone()?)
            .stderr(out);
        #[cfg(windows)]
        command.creation_flags(NO_CONSOLE);
        command
            .spawn()
            .or_else(|e| said(format!("Java could not be started: {e}")))
    }
}

/// Replaces `${names}` once: a value that looks like one, such as a folder, stays as it is.
fn fill(word: &str, values: &HashMap<&str, String>) -> String {
    let mut out = String::new();
    let mut rest = word;
    while let Some(start) = rest.find("${") {
        let Some(end) = rest[start..].find('}') else { break };
        out.push_str(&rest[..start]);
        match values.get(&rest[start + 2..start + end]) {
            Some(value) => out.push_str(value),
            None => out.push_str(&rest[start..=start + end]),
        }
        rest = &rest[start + end + 1..];
    }
    out + rest
}

/// Old versions write what they sign in with into their log.
pub fn without_tokens(log: &str) -> String {
    let mut out = String::with_capacity(log.len());
    let mut rest = log;
    while let Some(at) = rest.find("token:") {
        let (before, secret) = rest.split_at(at + "token:".len());
        out.push_str(before);
        let end = secret
            .find(|c: char| c == ':' || c == ')' || c.is_whitespace())
            .unwrap_or(secret.len());
        out.push_str(if end > 0 { "…" } else { "" });
        rest = &secret[end..];
    }
    out + rest
}

/// What a log says about why the game ended, in words that help.
pub fn explain(log: &str) -> Option<String> {
    let has = |words: &str| log.contains(words);
    let line = |words: &str| {
        log.lines()
            .find(|l| l.contains(words))
            .map(|l| l.trim().to_owned())
    };
    if has("java.lang.OutOfMemoryError") || has("Could not reserve enough space") {
        return Some("The game ran out of memory. Give the instance more of it in its options.".into());
    }
    if has("UnsupportedClassVersionError") {
        return Some("A mod needs a newer Java than this version of the game has. Look for a build of the mod for this version.".into());
    }
    if has("LinuxDisplay.getAvailableDisplayModes") {
        return Some(
            "This version needs the program xrandr. Install it with the packages of your system.".into(),
        );
    }
    if has("GLFW error 65542") || has("Pixel format not accelerated") || has("does not support OpenGL") {
        return Some("The graphics driver has no OpenGL that the game can use. Update the driver.".into());
    }
    if has("Incompatible mods found!")
        || has("Incompatible mod set")
        || has("Missing or unsupported mandatory dependencies")
    {
        let details: Vec<&str> = log
            .lines()
            .map(str::trim)
            .filter(|l| l.starts_with("- ") || l.contains("Mod ID:"))
            .take(6)
            .collect();
        return Some(
            format!("Some mods do not fit together. {}", details.join(" "))
                .trim()
                .to_owned(),
        );
    }
    if has("DuplicateModsFoundException") || has("Found duplicate mods") {
        return Some("The same mod is there twice. Remove one of the two.".into());
    }
    // Forge names the file it blames; Fabric's crash reports do so for mixins.
    line("Mod File:")
        .or_else(|| line("Failure message:"))
        .or_else(|| {
            log.lines()
                .find(|l| l.contains("Mixin apply for mod"))
                .map(|l| l.trim().to_owned())
        })
        .map(|l| format!("A mod seems to be the cause. {l}"))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::auth::Account;

    #[test]
    fn the_game_hears_which_kind_of_account_plays() {
        let player = |kind| Player {
            account: Account {
                uuid: "abc".into(),
                name: "Kit".into(),
                skin: String::new(),
                checked: 0,
                kind,
            },
            token: "0".into(),
            unchecked: false,
        };
        assert_eq!(Session::from(&player(Kind::Microsoft)).user_type, "msa");
        assert_eq!(Session::from(&player(Kind::Offline)).user_type, "legacy");
    }

    #[test]
    fn placeholders_are_filled_once() {
        let values = HashMap::from([("a", "${b}".to_owned()), ("b", "x".to_owned())]);
        assert_eq!(
            fill("-p=${a}:${b}:${unknown}:${", &values),
            "-p=${b}:x:${unknown}:${"
        );
    }

    #[test]
    fn tokens_do_not_leave_the_log() {
        let log = "Setting user: A\n(Session ID is token:eyJh.bc-d:0123)\ntoken: none";
        assert_eq!(
            without_tokens(log),
            "Setting user: A\n(Session ID is token:…:0123)\ntoken: none"
        );
    }

    #[test]
    fn a_crash_is_explained_or_left_alone() {
        assert!(
            explain("x\njava.lang.OutOfMemoryError: Java heap space")
                .unwrap()
                .contains("memory")
        );
        let mods =
            "Incompatible mods found!\n\t - Mod 'Iris' requires version 0.6 of 'Sodium', which is missing!";
        assert!(explain(mods).unwrap().contains("Sodium"));
        assert_eq!(explain("Stopping!"), None);
    }
}
