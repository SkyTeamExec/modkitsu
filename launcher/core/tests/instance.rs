mod common;

use std::{fs, io::Write, path::Path};

use common::{Request, ok, serve, status};
use modkitsu_core::{
    content::{Kind, Query, Sites, Source},
    download::Progress,
    instance::{Dropped, Instance, Instances, split},
    loader::Loader,
    pack,
    share::Link,
};
use serde_json::json;
use sha1::Sha1;
use sha2::{Digest, Sha512};

fn hex(bytes: &[u8]) -> String {
    Sha512::digest(bytes).iter().map(|b| format!("{b:02x}")).collect()
}

/// A picture of one's own stays with the instance, and only a PNG may be one: it ends up in a page.
#[test]
fn an_instance_takes_a_picture() {
    let dir = tempfile::tempdir().unwrap();
    let all = Instances::new(dir.path());
    let id = all.create(fabric("Mine")).unwrap().id;
    let draw = |picture: &str| {
        let options = json!({"name": "Mine", "java_args": "", "picture": picture});
        all.change(&id, serde_json::from_value(options).unwrap())
    };
    let png = "data:image/png;base64,iVBORw0KGgo=";
    assert_eq!(draw(png).unwrap().picture, png);
    assert_eq!(all.get(&id).unwrap().picture, png);
    let large = format!("{png}{}", "A".repeat(256 << 10));
    for bad in [
        "https://example.com/a.png",
        "data:image/svg+xml;base64,PHN2Zz4=",
        "data:image/png;base64,PHN2Zz4=",
        &large,
    ] {
        assert!(draw(bad).is_err(), "{:.40}", bad);
    }
    assert_eq!(all.get(&id).unwrap().picture, png);
    assert_eq!(draw("").unwrap().picture, "");
}

fn fabric(name: &str) -> Instance {
    Instance {
        name: name.into(),
        game: "1.21.4".into(),
        loader: Loader::Fabric,
        ..Instance::default()
    }
}

/// Our site with two others behind it: Modrinth with a mod that needs a library, each in two versions, and
/// CurseForge with the same library and a mod that needs it.
fn site(r: &Request, at: &str) -> common::Answer {
    let version = |id: &str, project: &str, loader: &str, game: &str, day: u32, kind: &str, needs: &str| {
        let sha = hex(id.as_bytes());
        format!(
            r#"{{"id":"{id}","project_id":"{project}","version_number":"{day}","channel":"{kind}","status":"published",
            "published_at":"2026-01-0{day}","game_versions":["{game}"],"loaders":["{loader}"],"dependencies":[{needs}],
            "files":[{{"url":"{at}/file/{id}","filename":"{id}.jar","is_primary":true,"size_bytes":{},"sha512":"{sha}"}}]}}"#,
            id.len()
        )
    };
    let need = r#"{"project_id":"lib","version_id":null,"kind":"required"}"#;
    // CurseForge knows files by another sum.
    let curse = |id: &str, project: &str, url: &str, needs: &str| {
        let sha: String = Sha1::digest(id).iter().map(|b| format!("{b:02x}")).collect();
        format!(
            r#"{{"id":"{id}","project_id":"{project}","version_number":"1","channel":"release","status":"published",
            "published_at":"2026-01-09","game_versions":["1.21.4"],"loaders":["fabric"],"dependencies":[{needs}],
            "files":[{{"url":"{url}","filename":"{id}.jar","is_primary":true,"size_bytes":{},"sha1":"{sha}"}}]}}"#,
            id.len()
        )
    };
    let path = r.path.split('?').next().unwrap();
    if let Some(path) = path.strip_prefix("/v1/content/curseforge/projects/") {
        let need = r#"{"project_id":"7","version_id":null,"kind":"required"}"#;
        return match path {
            "7" => ok(r#"{"id":"7","title":"Lib","type":"mod","marks":["lib/ann"]}"#),
            "8" => ok(r#"{"id":"8","title":"Other","type":"mod","marks":["other/bob"]}"#),
            "9" => ok(r#"{"id":"9","title":"Closed","type":"mod","marks":[]}"#),
            "7/versions" => ok(format!(
                r#"{{"items":[{}]}}"#,
                curse("lib-c", "7", &format!("{at}/file/lib-c"), "")
            )),
            "8/versions" => ok(format!(
                r#"{{"items":[{}]}}"#,
                curse("other", "8", &format!("{at}/file/other"), need)
            )),
            "9/versions" => ok(format!(r#"{{"items":[{}]}}"#, curse("closed", "9", "", ""))),
            _ => status(404),
        };
    }
    match path.strip_prefix("/v1/content").unwrap_or(path) {
        "/modrinth/projects/main" | "/modrinth/projects/main-slug" => {
            ok(r#"{"id":"main","slug":"main-slug","title":"Main","type":"mod","marks":["main/ann"]}"#)
        }
        "/modrinth/projects/lib" => {
            ok(r#"{"id":"lib","slug":"lib","title":"Lib","type":"mod","marks":["lib/ann"]}"#)
        }
        "/modrinth/projects/main/versions" => ok(format!(
            r#"{{"items":[{},{},{},{}]}}"#,
            version("main-beta", "main", "fabric", "1.21.4", 4, "beta", need),
            version("main-forge", "main", "forge", "1.21.4", 3, "release", ""),
            version("main-2", "main", "fabric", "1.21.4", 2, "release", need),
            version("main-old", "main", "fabric", "1.20", 1, "release", ""),
        )),
        "/modrinth/projects/lib/versions" => ok(format!(
            r#"{{"items":[{}]}}"#,
            version("lib-1", "lib", "fabric", "1.21.4", 1, "release", "")
        )),
        "/modrinth/versions/lib-1" => ok(version("lib-1", "lib", "fabric", "1.21.4", 1, "release", "")),
        "/modrinth/versions/main-1" => ok(version("main-1", "main", "fabric", "1.21.4", 1, "release", "")),
        // Modrinth knows one by its sum, CurseForge another by its fingerprint.
        "/lookup" => {
            let asked: serde_json::Value = serde_json::from_str(&r.body).unwrap();
            let prints = asked["fingerprints"].as_object();
            let print = prints.and_then(|p| p.get(&hex(b"jar one")));
            let mut items = Vec::new();
            if r.body.contains(&hex(b"main-1")) {
                items.push(format!(
                    r#"{{"source":"modrinth","sha512":"{}","project":{{"id":"main","title":"Main","type":"mod","marks":[]}},"version":{}}}"#,
                    hex(b"main-1"),
                    version("main-1", "main", "fabric", "1.21.4", 1, "release", "")
                ));
            }
            if print.is_some_and(|p| p == 1_806_096_220_u64) {
                items.push(format!(
                    r#"{{"source":"curseforge","sha512":"{}","project":{{"id":"8","title":"Other","type":"mod","marks":[]}},"version":{}}}"#,
                    hex(b"jar one"),
                    curse("jar one", "8", "", "")
                ));
            }
            ok(format!(r#"{{"items":[{}]}}"#, items.join(",")))
        }
        "/updates" => ok(format!(
            r#"{{"items":[{{"source":"modrinth","project_id":"main","version":{}}}]}}"#,
            version("main-2", "main", "fabric", "1.21.4", 2, "release", need)
        )),
        _ => match path.strip_prefix("/file/") {
            Some(name) => ok(name.as_bytes()),
            None => status(404),
        },
    }
}

async fn sites() -> Sites {
    let at = std::sync::Arc::new(std::sync::OnceLock::new());
    let own = at.clone();
    let (url, _) = serve(move |r| site(r, own.get().map_or("", String::as_str))).await;
    at.set(url.clone()).unwrap();
    Sites {
        client: reqwest::Client::new(),
        modkitsu: url,
    }
}

#[tokio::test]
async fn a_mod_comes_with_what_it_needs_and_is_updated() {
    let dir = tempfile::tempdir().unwrap();
    let (sites, instances, progress) = (sites().await, Instances::new(dir.path()), Progress::default());
    let id = instances.create(fabric("One")).unwrap().id;
    let add = async |release: Option<&str>| {
        let plan = sites
            .plan(
                Source::Modrinth,
                "main-slug",
                release,
                &instances.look(&id).unwrap(),
            )
            .await
            .unwrap();
        instances.add(&sites.client, &id, plan, &progress).await.unwrap()
    };
    let names = |i: &Instance| i.items.iter().map(|i| (i.file.clone(), i.on)).collect::<Vec<_>>();

    // An old one, chosen by hand and switched off.
    assert_eq!(names(&add(Some("main-1")).await), [("main-1.jar".into(), true)]);
    let off = instances.switch(&id, Kind::Mod, "main-1.jar", false).unwrap();
    assert_eq!(names(&off), [("main-1.jar".into(), false)]);
    let updates = sites.updates(&off).await.unwrap();
    assert_eq!(
        (updates[0].file.as_str(), updates[0].release.id.as_str()),
        ("main-1.jar", "main-2")
    );

    // Of the newest that fits, with its library; the old one is gone, and it is still off.
    let after = add(None).await;
    assert_eq!(
        names(&after),
        [("lib-1.jar".into(), true), ("main-2.jar".into(), false)]
    );
    assert!(sites.updates(&after).await.unwrap().is_empty());
    let mods = instances.game(&id).unwrap().join("mods");
    assert_eq!(fs::read(mods.join("main-2.jar.disabled")).unwrap(), b"main-2");

    // Somebody puts a file there and deletes another.
    fs::write(mods.join("own.jar"), "mine").unwrap();
    fs::remove_file(mods.join("lib-1.jar")).unwrap();
    let seen = instances.look(&id).unwrap();
    assert_eq!(
        names(&seen),
        [("main-2.jar".into(), false), ("own.jar".into(), true)]
    );
    assert_eq!(seen.items[1].source, None);

    let plain = Instance {
        loader: Loader::Vanilla,
        ..seen
    };
    let problem = sites
        .plan(Source::Modrinth, "main", None, &plain)
        .await
        .unwrap_err();
    assert!(problem.to_string().contains("no version for 1.21.4"), "{problem}");
}

#[tokio::test]
async fn a_mod_of_two_sites_comes_once() {
    let dir = tempfile::tempdir().unwrap();
    let (sites, instances, progress) = (sites().await, Instances::new(dir.path()), Progress::default());
    let id = instances.create(fabric("One")).unwrap().id;
    let add = async |source: Source, project: &str| {
        let plan = sites
            .plan(source, project, None, &instances.look(&id).unwrap())
            .await?;
        instances.add(&sites.client, &id, plan, &progress).await
    };
    let files = |i: &Instance| i.items.iter().map(|i| i.file.clone()).collect::<Vec<_>>();

    // Its library is there already, from the other site.
    add(Source::Modrinth, "lib").await.unwrap();
    let both = add(Source::CurseForge, "8").await.unwrap();
    assert_eq!(files(&both), ["lib-1.jar", "other.jar"]);
    // Its sum was not known before.
    assert_eq!(both.items[1].sha512, hex(b"other"));

    // Asked for from the other site, it takes the place.
    let swapped = add(Source::CurseForge, "7").await.unwrap();
    assert_eq!(files(&swapped), ["lib-c.jar", "other.jar"]);
    assert!(!instances.game(&id).unwrap().join("mods/lib-1.jar").exists());

    let closed = add(Source::CurseForge, "9").await.unwrap_err().to_string();
    assert!(closed.contains("lets only CurseForge hand it out"), "{closed}");
}

#[tokio::test]
async fn a_search_is_one_question_to_our_site() {
    let answer = r#"{"items":[{"id":"u","slug":"fox","type":"mod","title":"Fox","icon":"ab","marks":["modrinth/fox"],
        "sources":[{"source":"modkitsu","id":"u"},{"source":"curseforge","id":"3"}]}],"more":true,"away":["modrinth"]}"#;
    let (at, asked) = serve(move |_| ok(answer)).await;
    let sites = Sites {
        client: reqwest::Client::new(),
        modkitsu: at.clone(),
    };
    let query = Query {
        words: "a&type=x#".into(),
        kind: Some(Kind::Mod),
        source: Some(Source::CurseForge),
        game: Some("1.21.4".into()),
        loaders: vec!["fabric".into()],
        categories: vec!["magic".into()],
        ..Query::default()
    };
    let found = sites.search(&query).await.unwrap();
    assert!(found.more && found.away == [Source::Modrinth] && found.items[0].sources.len() == 2);
    assert_eq!(found.items[0].icon, format!("{at}/launcher/icon/ab"));
    assert_eq!(asked.lock().unwrap().len(), 1);
    // Without a kind it is about everything.
    sites.search(&Query::default()).await.unwrap();
    let asked = asked.lock().unwrap();
    assert!(!asked[1].path.contains("type="));
    assert!(asked[0].path.starts_with("/v1/content/search?type=mod&"));
    assert!(asked[0].path.contains("q=a%26type%3Dx%23") && asked[0].path.contains("source=curseforge"));
    assert!(asked[0].path.contains("category=magic"));
}

#[tokio::test]
async fn a_page_about_a_project_has_what_its_site_says() {
    let (at, _) = serve(|asked| {
        ok(if asked.path.starts_with("/launcher/about/") {
            r#"{"html":"<p>Fast</p>","gallery":[{"url":"https://x/full"}],"authors":["Kit"]}"#
        } else if asked.path.contains("/content/") {
            r#"{"id":"p","title":"P","authors":["Ann"],"followers":7,"license":"MIT","published_at":"2020","links":{"wiki":"https://w"},
                "gallery":[{"url":"https://x/a","title":"Hills","description":""}]}"#
        } else {
            r#"{"id":"u","title":"U","authors":["0193"],"gallery":["abc"],"license":"MIT","created_at":"2021"}"#
        })
    })
    .await;
    let sites = Sites {
        client: reqwest::Client::new(),
        modkitsu: at,
    };
    let p = sites.whole_project(Source::Modrinth, "p").await.unwrap();
    assert_eq!(
        (p.html.as_str(), p.followers, p.authors),
        ("<p>Fast</p>", 7, vec!["Ann".to_owned()])
    );
    assert_eq!(
        (p.about.gallery[0].title.as_str(), p.about.links["wiki"].as_str()),
        ("Hills", "https://w")
    );
    let u = sites.whole_project(Source::ModKitsu, "u").await.unwrap();
    assert_eq!(
        (u.authors, u.about.published.as_str()),
        (vec!["Kit".to_owned()], "2021")
    );
    assert_eq!(u.about.gallery[0].url, "https://x/full");
}

fn archive(path: &Path, files: &[(&str, &str)]) {
    let mut zip = zip::ZipWriter::new(fs::File::create(path).unwrap());
    for (name, text) in files {
        zip.start_file(*name, zip::write::SimpleFileOptions::default())
            .unwrap();
        zip.write_all(text.as_bytes()).unwrap();
    }
    zip.finish().unwrap();
}

const PACK: &str = r#"{"formatVersion":1,"game":"minecraft","versionId":"1","name":"Pack: ü","files":[FILES],
    "dependencies":{"minecraft":"1.21.4","fabric-loader":"0.16.9"}}"#;

#[tokio::test]
async fn a_pack_becomes_an_instance_and_a_pack_again() {
    let dir = tempfile::tempdir().unwrap();
    let (sites, instances, progress) = (sites().await, Instances::new(dir.path()), Progress::default());
    let file = dir.path().join("x.mrpack");
    archive(
        &file,
        &[
            ("modrinth.index.json", &PACK.replace("FILES", "")),
            ("overrides/config/a.toml", "server"),
            ("client-overrides/config/a.toml", "client"),
            ("overrides/mods/own.jar", "jar"),
            ("notes.txt", "not for the game"),
        ],
    );
    let made = pack::import(&sites, &instances, &file, None, &progress)
        .await
        .unwrap();
    assert_eq!(
        (made.name.as_str(), made.id.as_str(), made.build.as_deref()),
        ("Pack: ü", "pack", Some("0.16.9"))
    );
    let game = instances.game(&made.id).unwrap();
    assert_eq!(fs::read_to_string(game.join("config/a.toml")).unwrap(), "client");
    assert!(!game.join("notes.txt").exists());
    assert_eq!(made.items[0].file, "own.jar");

    let out = dir.path().join("out.mrpack");
    fs::create_dir_all(game.join("saves/World")).unwrap();
    fs::write(game.join("saves/World/level.dat"), "").unwrap();
    pack::export(&sites, &instances, &made.id, Source::Modrinth, "2", &out)
        .await
        .unwrap();
    let zip = zip::ZipArchive::new(fs::File::open(&out).unwrap()).unwrap();
    let mut names: Vec<_> = zip.file_names().map(Result::unwrap).collect();
    names.sort_unstable();
    assert_eq!(
        names,
        [
            "modrinth.index.json",
            "overrides/config/a.toml",
            "overrides/mods/own.jar"
        ]
    );
    let problem = pack::export(&sites, &instances, &made.id, Source::ModKitsu, "2", &out)
        .await
        .unwrap_err();
    assert!(problem.to_string().contains("own.jar"), "{problem}");
    assert_eq!(instances.create(fabric("Pack!")).unwrap().id, "pack-2");
}

#[tokio::test]
async fn a_bad_pack_leaves_nothing() {
    let dir = tempfile::tempdir().unwrap();
    let (sites, instances, progress) = (sites().await, Instances::new(dir.path()), Progress::default());
    let file = dir.path().join("x.mrpack");
    let one = |path: &str, url: &str| {
        let file = format!(
            r#"{{"path":"{path}","hashes":{{"sha1":"a","sha512":"b"}},"downloads":["{url}"],"fileSize":1}}"#
        );
        PACK.replace("FILES", &file)
    };
    let good = "https://cdn.modrinth.com/data/x";
    for files in [
        vec![("modrinth.index.json", one("../../evil.jar", good))],
        vec![(
            "modrinth.index.json",
            one("mods/a.jar", "https://evil.example/a.jar"),
        )],
        vec![(
            "modrinth.index.json",
            one("mods/a.jar", "http://cdn.modrinth.com/a.jar"),
        )],
        vec![
            ("modrinth.index.json", PACK.replace("FILES", "")),
            ("overrides/../../evil.txt", "x".into()),
        ],
        vec![("something.json", "{}".into())],
    ] {
        let files: Vec<(&str, &str)> = files.iter().map(|(n, t)| (*n, t.as_str())).collect();
        archive(&file, &files);
        assert!(
            pack::import(&sites, &instances, &file, None, &progress)
                .await
                .is_err(),
            "{files:?}"
        );
        assert!(instances.list().is_empty(), "{files:?}");
    }
    assert_eq!(
        fs::read_dir(dir.path()).unwrap().count(),
        2,
        "the pack and the empty folder of instances"
    );
}

#[test]
fn worlds_are_copied_before_the_version_changes() {
    let dir = tempfile::tempdir().unwrap();
    let instances = Instances::new(dir.path());
    let id = instances.create(fabric("CON")).unwrap().id;
    assert_eq!(id, "instance-con");
    let world = instances.game(&id).unwrap().join("saves/My World");
    fs::create_dir_all(world.join("region")).unwrap();
    fs::write(world.join("level.dat"), "level").unwrap();
    fs::write(world.join("region/r.0.0.mca"), "land").unwrap();
    assert_eq!(instances.worlds(&id).unwrap()[0].folder, "My World");

    let moved = instances
        .move_to(&id, "26.4.1".into(), Loader::Vanilla, None)
        .unwrap();
    assert!(!moved.installed && moved.game == "26.4.1");
    let backups = fs::read_dir(dir.path().join("instances").join(&id).join("backups")).unwrap();
    let backup = backups.map(|e| e.unwrap().path()).next().unwrap();
    let zip = zip::ZipArchive::new(fs::File::open(backup).unwrap()).unwrap();
    assert!(
        zip.file_names()
            .any(|n| n.unwrap() == "saves/My World/region/r.0.0.mca")
    );

    for bad in ["..", "../..", "a/b", ""] {
        assert!(
            instances.get(bad).is_err() && instances.delete(bad).is_err(),
            "{bad}"
        );
    }
    instances.delete(&id).unwrap();
    assert!(instances.list().is_empty());
}

#[tokio::test]
async fn files_put_into_the_folder_say_where_they_are_from() {
    let dir = tempfile::tempdir().unwrap();
    let (sites, instances) = (sites().await, Instances::new(dir.path()));
    let id = instances.create(fabric("One")).unwrap().id;
    let mods = instances.game(&id).unwrap().join("mods");
    fs::create_dir_all(&mods).unwrap();
    // Whatever they are called there, and also while they are off.
    fs::write(mods.join("renamed.jar"), "main-1").unwrap();
    fs::write(mods.join("other.jar.disabled"), "jar one").unwrap();
    fs::write(mods.join("mine.jar"), "mine").unwrap();
    let items = pack::recognise(&sites, &instances, &id).await.unwrap().items;
    let about = |file: &str| {
        let i = items.iter().find(|i| i.file == file).unwrap();
        (
            i.title.as_str(),
            i.number.as_str(),
            i.source,
            i.project.as_deref(),
            i.on,
        )
    };
    assert_eq!(
        about("renamed.jar"),
        ("Main", "1", Some(Source::Modrinth), Some("main"), true)
    );
    assert_eq!(
        about("other.jar"),
        ("Other", "1", Some(Source::CurseForge), Some("8"), false)
    );
    assert_eq!(about("mine.jar"), ("mine.jar", "", None, None, true));
    // Without a connection they stay what they are.
    let nowhere = Sites {
        client: reqwest::Client::new(),
        modkitsu: "http://127.0.0.1:1".into(),
    };
    assert_eq!(
        pack::recognise(&nowhere, &instances, &id).await.unwrap().items,
        items
    );
}

#[test]
fn what_is_dropped_goes_where_it_belongs() {
    let dir = tempfile::tempdir().unwrap();
    let instances = Instances::new(dir.path());
    let id = instances.create(fabric("One")).unwrap().id;
    let game = instances.game(&id).unwrap();
    let file = dir.path().join("dropped");
    let drop = |name: &str, files: &[(&str, &str)]| {
        archive(&file, files);
        instances.put(&id, name, &file)
    };
    assert_eq!(
        drop("a.jar", &[("fabric.mod.json", "{}")]).unwrap(),
        Dropped::File(Kind::Mod)
    );
    assert!(game.join("mods/a.jar").is_file());
    let look = [("pack.mcmeta", "{}"), ("assets/x.png", "")];
    assert_eq!(
        drop("Look.zip", &look).unwrap(),
        Dropped::File(Kind::ResourcePack)
    );
    assert!(game.join("resourcepacks/Look.zip").is_file());
    let light = [("shaders/final.fsh", "")];
    assert_eq!(drop("Light.zip", &light).unwrap(), Dropped::File(Kind::Shader));
    assert!(game.join("shaderpacks/Light.zip").is_file());

    // A world comes with its folder or without, and never over another one.
    let world = [
        ("My World/level.dat", "level"),
        ("My World/region/r.0.0.mca", "land"),
        ("readme.txt", ""),
    ];
    assert_eq!(drop("w.zip", &world).unwrap(), Dropped::World("My World".into()));
    assert_eq!(
        fs::read(game.join("saves/My World/region/r.0.0.mca")).unwrap(),
        b"land"
    );
    assert!(!game.join("saves/readme.txt").exists());
    assert_eq!(
        drop("w.zip", &world).unwrap(),
        Dropped::World("My World (2)".into())
    );
    let bare = [("level.dat", "level")];
    assert_eq!(
        drop("Island.zip", &bare).unwrap(),
        Dropped::World("Island".into())
    );

    let evil = [("W/level.dat", ""), ("W/../../../evil.txt", "x")];
    assert!(drop("evil.zip", &evil).is_err());
    assert!(!game.join("saves/W").exists() && !dir.path().join("evil.txt").exists());
    for (name, files) in [
        ("pack.mrpack", &[("modrinth.index.json", "{}")][..]),
        ("data.zip", &[("pack.mcmeta", "{}"), ("data/x.json", "{}")]),
        ("notes.zip", &[("notes.txt", "")]),
        ("../a.jar", &[("a", "")]),
        ("virus.exe", &[("a", "")]),
    ] {
        assert!(drop(name, files).is_err(), "{name}");
    }
    fs::write(&file, "no archive").unwrap();
    assert!(instances.put(&id, "b.jar", &file).is_err());
}

#[test]
fn files_and_words_of_the_person() {
    let dir = tempfile::tempdir().unwrap();
    let instances = Instances::new(dir.path());
    let id = instances.create(fabric("One")).unwrap().id;
    let own = dir.path().join("own.jar");
    fs::write(&own, "mine").unwrap();
    instances.take(&id, Kind::Mod, &own).unwrap();
    assert!(instances.take(&id, Kind::Shader, &own).is_err());
    assert_eq!(instances.look(&id).unwrap().items[0].title, "own.jar");
    assert_eq!(
        split(r#" -Da=1  "-Db=C:\My Mods" '' -Dc="x y"z "#),
        ["-Da=1", r"-Db=C:\My Mods", "", "-Dc=x yz"]
    );
}

#[tokio::test]
async fn a_shared_instance_is_copied_and_follows_its_owner() {
    let dir = tempfile::tempdir().unwrap();
    let (sites, instances, progress) = (sites().await, Instances::new(dir.path()), Progress::default());
    let from = instances.create(fabric("Theirs")).unwrap().id;
    let plan = sites
        .plan(
            Source::Modrinth,
            "main-slug",
            Some("main-1"),
            &instances.look(&from).unwrap(),
        )
        .await
        .unwrap();
    instances
        .add(&sites.client, &from, plan, &progress)
        .await
        .unwrap();
    let plan = sites
        .plan(Source::Modrinth, "lib", None, &instances.look(&from).unwrap())
        .await
        .unwrap();
    instances
        .add(&sites.client, &from, plan, &progress)
        .await
        .unwrap();
    fs::write(instances.game(&from).unwrap().join("mods/own.jar"), "own").unwrap();
    fs::write(instances.game(&from).unwrap().join("options.txt"), "fov:1").unwrap();
    instances.switch(&from, Kind::Mod, "lib-1.jar", false).unwrap();

    let what = instances.gather(&from).unwrap();
    assert_eq!(what.items.len(), 2);
    assert_eq!(what.missing, ["own.jar"]);
    assert_eq!(what.options, "fov:1");

    let link = |revision| Link {
        id: "i".into(),
        code: "ABCD2345".into(),
        revision,
        mine: false,
        files: Vec::new(),
    };
    let made = instances
        .adopt(&sites, &what, link(1), None, &progress)
        .await
        .unwrap();
    let files = |i: &Instance| i.items.iter().map(|i| (i.file.clone(), i.on)).collect::<Vec<_>>();
    assert_eq!(made.name, "Theirs");
    assert_eq!(
        files(&made),
        [("lib-1.jar".into(), false), ("main-1.jar".into(), true)]
    );
    let options = instances.game(&made.id).unwrap().join("options.txt");
    assert_eq!(fs::read_to_string(&options).unwrap(), "fov:1");

    // The owner drops one; what the person added and their settings stay theirs.
    fs::write(instances.game(&made.id).unwrap().join("mods/mine.jar"), "mine").unwrap();
    fs::write(&options, "fov:9").unwrap();
    let mut next = what.clone();
    next.items.retain(|i| i.project == "main");
    let after = instances
        .adopt(&sites, &next, link(2), Some(&made.id), &progress)
        .await
        .unwrap();
    assert_eq!(
        files(&after),
        [("main-1.jar".into(), true), ("mine.jar".into(), true)]
    );
    assert_eq!(after.share.unwrap().revision, 2);
    assert_eq!(fs::read_to_string(&options).unwrap(), "fov:9");
}
