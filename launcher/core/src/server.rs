//! Playing on a server of ModKitsu: the instance that is only for it, with the mods it has, and its
//! place in the list of servers of the game.

use std::{
    collections::{BTreeMap, HashSet},
    fs,
    io::{Cursor, Read as _, Write as _},
    path::Path,
    time::Duration,
};

use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256, Sha512};

use crate::{
    Result,
    content::{Kind, Release, Remote, Source, Wanted},
    download::{Progress, hex},
    instance::{Instance, Instances},
    launch::AuthMode,
    loader::Loader,
    modkitsu::ModKitsu,
    said,
};

/// What ModKitsu says of a server.
#[derive(Clone, Debug, Deserialize)]
pub struct Page {
    pub id: String,
    pub code: String,
    pub title: String,
    /// A path on the site, or empty.
    pub icon: String,
    /// Empty for one behind a relay, and for who may not join.
    pub address: String,
    pub loader: String,
    pub game_version: String,
    pub online_mode: bool,
    pub relay: bool,
    pub running: bool,
    pub may_join: bool,
    /// Its scripts and settings come along with its mods.
    #[serde(default)]
    pub client_files: bool,
}

impl Page {
    /// Says why somebody cannot play there, before anything is made or started.
    pub fn check(&self, mode: AuthMode) -> Result<()> {
        if mode == AuthMode::Demo {
            return said("The demo joins no servers.");
        }
        if self.online_mode && mode != AuthMode::Microsoft {
            return said(
                "This server only lets Microsoft accounts in. Choose yours in the account menu, then press Play again.",
            );
        }
        if !self.may_join {
            return said("This server is private. Ask to join on its page, and its owner decides.");
        }
        if !self.running {
            return said("This server is not running right now.");
        }
        if !self.relay && self.address.is_empty() {
            return said("The owner has not said at which address players join.");
        }
        Ok(())
    }

    /// What the game needs for it. Paper and its like are joined with the plain game.
    pub fn loader(&self) -> Loader {
        match self.loader.as_str() {
            "fabric" => Loader::Fabric,
            "quilt" => Loader::Quilt,
            "forge" => Loader::Forge,
            "neoforge" => Loader::NeoForge,
            _ => Loader::Vanilla,
        }
    }
}

#[derive(Clone, Debug, Deserialize)]
pub struct Mod {
    pub file: String,
    pub size: u64,
    pub sha512: String,
    /// Empty if no site knows it.
    pub source: String,
    pub project_id: String,
    pub version_id: String,
    pub title: String,
    pub icon: String,
    pub version: String,
    pub client_side: String,
    /// Empty if its site does not let others hand it out.
    pub url: String,
}

/// What an instance remembers of the server it is for.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct Home {
    pub id: String,
    #[serde(default)]
    pub code: String,
    /// Where the game found it last.
    #[serde(default)]
    pub address: String,
    /// The SHA-512 of the mods that came for it. What else lies there is the person's own.
    #[serde(default)]
    pub mods: Vec<String>,
    /// The scripts and settings that came from it, by path, with their SHA-512 as they came.
    #[serde(default)]
    pub files: BTreeMap<String, String>,
}

/// A mod that needs a word from the person.
#[derive(Clone, Debug, Serialize)]
pub struct Asks {
    pub file: String,
    pub title: String,
    pub size: u64,
    pub sha512: String,
    pub source: String,
    pub project: String,
}

impl From<&Mod> for Asks {
    fn from(m: &Mod) -> Self {
        Self {
            file: m.file.clone(),
            title: m.title.clone(),
            size: m.size,
            sha512: m.sha512.clone(),
            source: m.source.clone(),
            project: m.project_id.clone(),
        }
    }
}

impl ModKitsu {
    pub async fn server_page(&self, code: &str) -> Result<Page> {
        Ok(self.of_play(code, "", 30).await?.json().await?)
    }

    /// What players need. Plugins and what only runs on the server is not among it.
    pub async fn server_mods(&self, page: &Page) -> Result<Vec<Mod>> {
        if page.loader() == Loader::Vanilla {
            return Ok(Vec::new());
        }
        #[derive(Deserialize)]
        struct All {
            items: Vec<Mod>,
        }
        // The machine of the server reads all of its files for this.
        let all: All = self.of_play(&page.code, "/mods", 120).await?.json().await?;
        let mut mods = all.items;
        mods.retain(|m| m.client_side != "unsupported");
        // The machine belongs to somebody else, so nothing it says is taken for granted.
        let plain = |m: &Mod| {
            m.file.to_ascii_lowercase().ends_with(".jar")
                && !m.file.contains('/')
                && m.sha512.len() == 128
                && m.sha512.bytes().all(|b| b.is_ascii_hexdigit())
        };
        if let Some(odd) = mods.iter().find(|m| !plain(m)) {
            return said(format!("The server names a file that is no mod: “{}”.", odd.file));
        }
        Ok(mods)
    }
}

/// The mods that no site knows and that are not here yet: they need the person's yes.
pub fn strangers(mods: &[Mod], instance: Option<&Instance>) -> Vec<Asks> {
    mods.iter()
        .filter(|m| m.source.is_empty() && !here(instance, m))
        .map(Asks::from)
        .collect()
}

/// The mods that people can only get from the page of their maker.
pub fn by_hand(mods: &[Mod], instance: &Instance) -> Vec<Asks> {
    mods.iter()
        .filter(|m| !m.source.is_empty() && m.url.is_empty() && !here(Some(instance), m))
        .map(Asks::from)
        .collect()
}

fn here(instance: Option<&Instance>, m: &Mod) -> bool {
    instance.is_some_and(|i| i.items.iter().any(|item| item.sha512 == m.sha512))
}

impl Instances {
    pub fn of_server(&self, id: &str) -> Option<Instance> {
        let of = |i: &Instance| i.server.as_ref().is_some_and(|s| s.id == id);
        self.list().into_iter().find(of)
    }

    /// Makes the instance have what the server has: new ones come, and those that came for it before and
    /// are not wanted any more go. Nothing goes before all is here.
    pub async fn follow(
        &self,
        client: &reqwest::Client,
        site: &ModKitsu,
        page: &Page,
        id: &str,
        mods: &[Mod],
        progress: &Progress,
    ) -> Result<Instance> {
        let mut instance = self.look(id)?;
        let missing: Vec<&Mod> = mods.iter().filter(|m| !here(Some(&instance), m)).collect();
        progress.at("Downloading the mods of the server");
        for m in missing.iter().filter(|m| m.source.is_empty()) {
            self.fetch_stranger(site, page, id, m, progress).await?;
        }
        let known = missing.iter().filter(|m| !m.source.is_empty());
        let known = known.map(|m| wanted(site, m)).collect::<Result<Vec<_>>>()?;
        if !known.is_empty() {
            self.add(client, id, known, progress).await?;
        }
        instance = self.look(id)?;
        let now: HashSet<&str> = mods.iter().map(|m| m.sha512.as_str()).collect();
        let before = instance.server.clone().unwrap_or_default();
        for item in instance.items.iter().filter(|i| i.kind == Kind::Mod) {
            if now.contains(item.sha512.as_str()) {
                if !item.on {
                    self.switch(id, Kind::Mod, &item.file, true)?;
                }
            } else if before.mods.contains(&item.sha512) {
                self.remove(id, Kind::Mod, &item.file)?;
            }
        }
        let files = self.follow_files(site, page, id, &before.files, progress).await?;
        instance = self.look(id)?;
        // What the person had put there before the server wanted it stays theirs.
        let came = |m: &&Mod| before.mods.contains(&m.sha512) || missing.iter().any(|n| n.sha512 == m.sha512);
        instance.server = Some(Home {
            id: page.id.clone(),
            code: page.code.clone(),
            address: before.address,
            mods: mods.iter().filter(came).map(|m| m.sha512.clone()).collect(),
            files,
        });
        self.save(&instance)?;
        Ok(instance)
    }

    /// Brings the scripts and settings of the server up to date. A file is written when the server's
    /// is new, so a change of their own stays until then; one the server dropped goes unless changed.
    async fn follow_files(
        &self,
        site: &ModKitsu,
        page: &Page,
        id: &str,
        before: &BTreeMap<String, String>,
        progress: &Progress,
    ) -> Result<BTreeMap<String, String>> {
        let mut zip = Vec::new();
        if page.client_files {
            progress.at("Downloading the settings of the server");
            let mut answer = site.of_play(&page.code, "/files", 1800).await?;
            while let Some(chunk) = answer.chunk().await? {
                zip.extend_from_slice(&chunk);
                if zip.len() > MOST_SHARED {
                    return said("The settings of this server are too large.");
                }
            }
        }
        let game = self.game(id)?;
        let sum = |bytes: &[u8]| hex(&Sha512::digest(bytes));
        let mut now = BTreeMap::new();
        if !zip.is_empty() {
            let mut archive = zip::ZipArchive::new(Cursor::new(zip))?;
            let mut left = MOST_SHARED as u64;
            for n in 0..archive.len() {
                let entry = archive.by_index(n)?;
                let path = entry.name()?.into_owned();
                // Checked here too: whoever runs the server decides what is in the zip.
                if !entry.is_file() || !shared(&path) {
                    return said(format!("This server sends “{path}”, which is not a setting."));
                }
                let to = crate::inside(&game, &path)?;
                let mut bytes = Vec::new();
                entry.take(left + 1).read_to_end(&mut bytes)?;
                left = match left.checked_sub(bytes.len() as u64) {
                    Some(left) => left,
                    None => return said("The settings of this server are too large."),
                };
                let new = sum(&bytes);
                if before.get(&path) != Some(&new) || !to.is_file() {
                    if let Some(dir) = to.parent() {
                        fs::create_dir_all(dir)?;
                    }
                    crate::write(&to, &bytes)?;
                }
                now.insert(path, new);
            }
        }
        for (path, old) in before.iter().filter(|(path, _)| !now.contains_key(*path)) {
            let file = crate::inside(&game, path)?;
            if fs::read(&file).is_ok_and(|have| sum(&have) == *old) {
                fs::remove_file(file)?;
            }
        }
        Ok(now)
    }

    /// One that only the server has comes from there, and only if it is what the person said yes to.
    async fn fetch_stranger(
        &self,
        site: &ModKitsu,
        page: &Page,
        id: &str,
        m: &Mod,
        progress: &Progress,
    ) -> Result<()> {
        use std::sync::atomic::Ordering::Relaxed;
        let to = self.path(id, Kind::Mod, &m.file, true)?;
        if let Some(dir) = to.parent() {
            fs::create_dir_all(dir)?;
        }
        progress.total.fetch_add(m.size, Relaxed);
        let part = format!("/mods/{}/content", m.sha512);
        let mut answer = site.of_play(&page.code, &part, 1800).await?;
        // Beside its place, and with a name the game does not load.
        let mut arrives = beside(&to)?;
        let (mut hash, mut size) = (Sha512::new(), 0);
        while let Some(chunk) = answer.chunk().await? {
            size += chunk.len() as u64;
            if size > m.size {
                break;
            }
            hash.update(&chunk);
            arrives.1.write_all(&chunk)?;
            progress.done.fetch_add(chunk.len() as u64, Relaxed);
        }
        drop(arrives.1);
        if size != m.size || hex(&hash.finalize()) != m.sha512.to_ascii_lowercase() {
            let _ = fs::remove_file(&arrives.0);
            return said(format!(
                "“{}” did not arrive as the server describes it. Try again.",
                m.file
            ));
        }
        Ok(fs::rename(arrives.0, to)?)
    }

    /// Puts the server into the list of the game, so that whoever leaves it finds it there.
    pub fn list_server(&self, id: &str, title: &str, address: &str) -> Result<()> {
        let mut instance = self.get(id)?;
        let file = self.game(id)?.join("servers.dat");
        let old = instance.server.as_ref().map(|s| s.address.clone());
        let have = match fs::read(&file) {
            Ok(have) => have,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => Vec::new(),
            Err(e) => return Err(e.into()),
        };
        // A list that cannot be read stays as it is; the game still joins by itself.
        if let Some(list) = with_server(&have, title, address, old.as_deref()) {
            crate::write(&file, &list)?;
        }
        if let Some(server) = &mut instance.server {
            address.clone_into(&mut server.address);
            self.save(&instance)?;
        }
        Ok(())
    }
}

const MOST_SHARED: usize = 100 << 20;

/// Whether a path of the server's zip is a script or setting: never a mod or anything that runs by itself.
fn shared(path: &str) -> bool {
    const FOLDERS: [&str; 7] = [
        "config/",
        "defaultconfigs/",
        "scripts/",
        "kubejs/startup_scripts/",
        "kubejs/client_scripts/",
        "kubejs/assets/",
        "kubejs/config/",
    ];
    const KINDS: [&str; 15] = [
        "js",
        "json",
        "json5",
        "toml",
        "snbt",
        "cfg",
        "conf",
        "properties",
        "txt",
        "zs",
        "png",
        "ogg",
        "mcmeta",
        "lang",
        "nbt",
    ];
    let kind = path.rsplit_once('.').map(|(_, k)| k.to_ascii_lowercase());
    FOLDERS.iter().any(|f| path.starts_with(f)) && kind.is_some_and(|k| KINDS.contains(&k.as_str()))
}

#[test]
fn only_settings_and_scripts_are_taken() {
    assert!(shared("config/a.toml") && shared("kubejs/client_scripts/x.JS"));
    for bad in [
        "mods/a.jar",
        "config/a.jar",
        "options.txt",
        "kubejs/server_scripts/a.js",
        "config",
    ] {
        assert!(!shared(bad), "{bad}");
    }
}

fn beside(to: &Path) -> Result<(std::path::PathBuf, fs::File)> {
    let mut name = to.as_os_str().to_owned();
    name.push(".part");
    let path = name.into();
    let file = fs::File::create(&path)?;
    Ok((path, file))
}

fn wanted(site: &ModKitsu, m: &Mod) -> Result<Wanted> {
    let source = match m.source.as_str() {
        "modkitsu" => Source::ModKitsu,
        "modrinth" => Source::Modrinth,
        "curseforge" => Source::CurseForge,
        other => {
            return said(format!(
                "This launcher does not know the site “{other}”. Update it."
            ));
        }
    };
    Ok(Wanted {
        kind: Kind::Mod,
        title: m.title.clone(),
        icon: if source == Source::ModKitsu && !m.icon.is_empty() {
            format!("{}/launcher/icon/{}", site.site, m.icon)
        } else {
            m.icon.clone()
        },
        marks: Vec::new(),
        release: Release {
            source,
            id: m.version_id.clone(),
            project: m.project_id.clone(),
            number: m.version.clone(),
            channel: "release".into(),
            published: String::new(),
            changelog: String::new(),
            games: Vec::new(),
            loaders: Vec::new(),
            needs: Vec::new(),
            file: Remote {
                url: m.url.clone(),
                name: m.file.clone(),
                size: m.size,
                sha512: m.sha512.to_ascii_lowercase(),
                sha1: String::new(),
            },
        },
    })
}

/// The door of a server is at the same place each time: the game and some mods remember servers by address.
/// Below what systems hand out by themselves.
pub(crate) fn port_of(server: &str) -> u16 {
    let sum = Sha256::digest(server.as_bytes());
    20_000 + u16::from_be_bytes([sum[0], sum[1]]) % 12_000
}

// `servers.dat` is one compound of NBT that is not compressed: {"servers": [{"name", "ip", …}, …]}.
const LIST: u8 = 9;
const COMPOUND: u8 = 10;
const STRING: u8 = 8;

/// The list with the server first, and without the place it had. None if it cannot be read.
fn with_server(list: &[u8], title: &str, address: &str, old: Option<&str>) -> Option<Vec<u8>> {
    let mut entry = Vec::new();
    for (name, value) in [("name", title), ("ip", address)] {
        entry.push(STRING);
        entry.extend(string(name));
        entry.extend(string(value));
    }
    // Without its own icon the game asks the server for it.
    let end = 0;
    if list.is_empty() {
        let mut new = vec![COMPOUND, 0, 0, LIST];
        new.extend(string("servers"));
        new.push(COMPOUND);
        new.extend(1_u32.to_be_bytes());
        new.extend(entry);
        new.extend([end, end]);
        return Some(new);
    }
    let mut at = Reader { all: list, at: 0 };
    if at.byte()? != COMPOUND {
        return None;
    }
    at.string()?;
    loop {
        let tag = at.byte()?;
        if tag == end {
            return None;
        }
        let name = at.string()?;
        if tag != LIST || name != b"servers" {
            at.skip(tag, 0)?;
            continue;
        }
        let begins = at.at;
        let (of, count) = (at.byte()?, at.number()?);
        if of != COMPOUND && count > 0 {
            return None;
        }
        let (mut kept, mut n) = (Vec::<u8>::new(), 1_u32);
        for _ in 0..count {
            let from = at.at;
            let ip = at.ip()?;
            if *ip == string(address)[2..] || old.is_some_and(|o| *ip == string(o)[2..]) {
                // How the person answered its resource pack stays, with all else but its name and place.
                let theirs = Reader { all: list, at: from }.rest(&["name", "ip"])?;
                entry.extend(theirs);
                continue;
            }
            kept.extend(&list[from..at.at]);
            n += 1;
        }
        let mut new = list[..begins].to_vec();
        new.push(COMPOUND);
        new.extend(n.to_be_bytes());
        new.extend(entry);
        new.push(end);
        new.extend(kept);
        new.extend(&list[at.at..]);
        return Some(new);
    }
}

/// As Java writes it: two bytes for its length, and letters beyond U+FFFF as two halves.
fn string(text: &str) -> Vec<u8> {
    let mut out = vec![0, 0];
    for unit in text.encode_utf16().take(10_000) {
        match unit {
            1..=0x7f => out.push(unit as u8),
            0 | 0x80..=0x7ff => out.extend([0xc0 | (unit >> 6) as u8, 0x80 | (unit & 0x3f) as u8]),
            _ => out.extend([
                0xe0 | (unit >> 12) as u8,
                0x80 | (unit >> 6 & 0x3f) as u8,
                0x80 | (unit & 0x3f) as u8,
            ]),
        }
    }
    let size = (out.len() - 2) as u16;
    out[..2].copy_from_slice(&size.to_be_bytes());
    out
}

struct Reader<'a> {
    all: &'a [u8],
    at: usize,
}

impl<'a> Reader<'a> {
    fn take(&mut self, n: usize) -> Option<&'a [u8]> {
        let end = self.at.checked_add(n)?;
        let taken = self.all.get(self.at..end)?;
        self.at = end;
        Some(taken)
    }
    fn byte(&mut self) -> Option<u8> {
        self.take(1).map(|b| b[0])
    }
    fn number(&mut self) -> Option<usize> {
        let n = i32::from_be_bytes(self.take(4)?.try_into().ok()?);
        usize::try_from(n).ok()
    }
    fn string(&mut self) -> Option<&'a [u8]> {
        let size = u16::from_be_bytes(self.take(2)?.try_into().ok()?);
        self.take(size.into())
    }
    fn skip(&mut self, tag: u8, deep: u8) -> Option<()> {
        // As deep as the game itself reads.
        if deep == 255 {
            return None;
        }
        match tag {
            1 => self.take(1).map(drop),
            2 => self.take(2).map(drop),
            3 | 5 => self.take(4).map(drop),
            4 | 6 => self.take(8).map(drop),
            7 | 11 | 12 => {
                let n = self.number()?;
                let each = [1, 4, 8][usize::from(tag.saturating_sub(10))];
                self.take(n.checked_mul(each)?).map(drop)
            }
            STRING => self.string().map(drop),
            LIST => {
                let (of, n) = (self.byte()?, self.number()?);
                // A list of nothing has no end to look for.
                if of == 0 {
                    return (n == 0).then_some(());
                }
                (0..n).try_for_each(|_| self.skip(of, deep + 1))
            }
            COMPOUND => loop {
                match self.byte()? {
                    0 => return Some(()),
                    tag => {
                        self.string()?;
                        self.skip(tag, deep + 1)?;
                    }
                }
            },
            _ => None,
        }
    }
    /// Goes through one entry, and says where its server is.
    fn ip(&mut self) -> Option<&'a [u8]> {
        let mut ip: &[u8] = &[];
        loop {
            match self.byte()? {
                0 => return Some(ip),
                tag => {
                    let name = self.string()?;
                    let from = self.at;
                    self.skip(tag, 0)?;
                    if tag == STRING && name == b"ip" {
                        ip = &self.all[from + 2..self.at];
                    }
                }
            }
        }
    }
    /// What an entry has besides these.
    fn rest(&mut self, but: &[&str]) -> Option<Vec<u8>> {
        let mut rest = Vec::new();
        loop {
            let from = self.at;
            match self.byte()? {
                0 => return Some(rest),
                tag => {
                    let name = self.string()?;
                    self.skip(tag, 0)?;
                    if !but.iter().any(|b| b.as_bytes() == name) {
                        rest.extend(&self.all[from..self.at]);
                    }
                }
            }
        }
    }
}

impl ModKitsu {
    async fn of_play(&self, code: &str, part: &str, patience: u64) -> Result<reqwest::Response> {
        let request = self.about_server(code, part).await?;
        let answer = request.timeout(Duration::from_secs(patience)).send().await?;
        crate::modkitsu::well(answer).await
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn names(list: &[u8]) -> Vec<(String, String)> {
        let mut at = Reader { all: list, at: 3 };
        assert_eq!(at.byte(), Some(LIST));
        at.string().unwrap();
        at.byte().unwrap();
        let n = at.number().unwrap();
        let found = (0..n).map(|_| {
            let from = at.at;
            let ip = at.ip().unwrap();
            let mut one = Reader { all: list, at: from };
            one.byte().unwrap();
            one.string().unwrap();
            let text = |b: &[u8]| String::from_utf8_lossy(b).into_owned();
            (text(one.string().unwrap()), text(ip))
        });
        let found = found.collect();
        assert_eq!(&list[at.at..], [0]);
        found
    }
    fn pair(name: &str, ip: &str) -> (String, String) {
        (name.into(), ip.into())
    }

    #[test]
    fn a_server_gets_its_place_in_the_list_of_the_game() {
        let first = with_server(&[], "Kebun", "127.0.0.1:20001", None).unwrap();
        assert_eq!(names(&first), [pair("Kebun", "127.0.0.1:20001")]);
        // Another one of the person's own stays, and the server is there once however often it is joined.
        let two = with_server(&first, "Other", "play.example.net", None).unwrap();
        let moved = with_server(&two, "Kebun 2", "127.0.0.1:3000", Some("127.0.0.1:20001")).unwrap();
        assert_eq!(
            names(&moved),
            [
                pair("Kebun 2", "127.0.0.1:3000"),
                pair("Other", "play.example.net")
            ]
        );
        let again = with_server(&moved, "Kebun 2", "127.0.0.1:3000", Some("127.0.0.1:3000")).unwrap();
        assert_eq!(names(&again), names(&moved));
    }

    #[test]
    fn what_the_person_answered_stays_and_nonsense_is_left_alone() {
        let list = with_server(&[], "A", "a:1", None).unwrap();
        // A byte named acceptTextures, before the end of the entry and of the list.
        let mut answered = list[..list.len() - 2].to_vec();
        answered.push(1);
        answered.extend(string("acceptTextures"));
        answered.extend([1, 0, 0]);
        let after = with_server(&answered, "B", "a:1", None).unwrap();
        assert_eq!(names(&after), [pair("B", "a:1")]);
        assert!(after.windows(14).any(|w| w == b"acceptTextures"));
        for bad in [&b"x"[..], &list[..list.len() - 3], &[10, 0, 0, 0]] {
            assert!(with_server(bad, "B", "b:1", None).is_none());
        }
    }

    #[test]
    fn letters_are_written_as_java_reads_them() {
        assert_eq!(string("é"), [0, 2, 0xc3, 0xa9]);
        assert_eq!(string("🦊"), [0, 6, 0xed, 0xa0, 0xbe, 0xed, 0xb6, 0x8a]);
    }

    #[test]
    fn an_account_of_another_kind_is_refused_before_the_game_starts() {
        let page = |online_mode| Page {
            client_files: false,
            id: "1".into(),
            code: "c".into(),
            title: "T".into(),
            icon: String::new(),
            address: "a:1".into(),
            loader: "paper".into(),
            game_version: "1.21.4".into(),
            online_mode,
            relay: false,
            running: true,
            may_join: true,
        };
        assert!(page(true).check(AuthMode::Offline).is_err());
        assert!(page(true).check(AuthMode::Microsoft).is_ok());
        assert!(page(false).check(AuthMode::Offline).is_ok());
        assert!(page(false).check(AuthMode::Demo).is_err());
        assert_eq!(page(true).loader(), Loader::Vanilla);
    }
}
