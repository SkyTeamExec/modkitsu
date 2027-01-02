use std::{fs, path::Path};

use modkitsu_core::{
    inside,
    launch::{Launch, Session},
    meta::{Meta, Platform, Shared, maven},
};

const WINDOWS: Platform = Platform {
    os: "windows",
    arch: "x86_64",
};
const LINUX: Platform = Platform {
    os: "linux",
    arch: "x86_64",
};
const MAC: Platform = Platform {
    os: "osx",
    arch: "arm64",
};

const OLD: &str = r#"{"id":"1.8","type":"release","mainClass":"Main","assetIndex":{"id":"1.8","sha1":"a","size":1,"url":"u"},
  "minecraftArguments":"--username ${auth_player_name} --accessToken ${auth_access_token}",
  "downloads":{"client":{"url":"u","sha1":"a","size":1}},
  "libraries":[
    {"name":"a:lib:1","downloads":{"artifact":{"path":"a/lib/1/lib-1.jar","url":"u","sha1":"a","size":1}}},
    {"name":"a:mac:1","rules":[{"action":"allow","os":{"name":"osx"}}],
     "downloads":{"artifact":{"path":"a/mac/1/mac-1.jar","url":"u","sha1":"a","size":1}}},
    {"name":"a:natives:1","natives":{"linux":"natives-linux","windows":"natives-windows-${arch}"},
     "extract":{"exclude":["META-INF/"]},
     "downloads":{"classifiers":{"natives-linux":{"path":"n-linux.jar","url":"u"},"natives-windows-64":{"path":"n-64.jar","url":"u"}}}}]}"#;

fn command(meta: &Meta, platform: Platform) -> Vec<String> {
    joining(meta, platform, None)
}
fn joining(meta: &Meta, platform: Platform, server: Option<&str>) -> Vec<String> {
    let shared = Shared::of(Path::new("/d"));
    let launch = Launch {
        meta,
        shared: &shared,
        platform,
        java: Path::new("java"),
        game: Path::new("/d/my game"),
        natives: Path::new("/d/natives"),
        memory: 2048,
        java_args: &[],
        size: Some((1280, 720)),
        world: None,
        server,
        through: &[],
    };
    let who = Session {
        name: "Kit".into(),
        uuid: "abc".into(),
        token: "secret".into(),
        user_type: "msa",
        demo: false,
    };
    launch.command(&who).unwrap()
}

#[test]
fn a_server_is_joined_at_once() {
    let end = |json: &str| {
        let all = joining(
            &serde_json::from_str(json).unwrap(),
            LINUX,
            Some("127.0.0.1:4242"),
        );
        all[all.len() - 4..].join(" ")
    };
    assert_eq!(end(OLD), "--server 127.0.0.1 --port 4242");
    let new = r#"{"id":"1.21","type":"release","mainClass":"Main","libraries":[],"downloads":{"client":{"url":"u","sha1":"a","size":1}},
      "arguments":{"jvm":[],"game":["--a","b",
      {"rules":[{"action":"allow","features":{"is_quick_play_multiplayer":true}}],
       "value":["--quickPlayMultiplayer","${quickPlayMultiplayer}"]}]}}"#;
    assert_eq!(end(new), "--a b --quickPlayMultiplayer 127.0.0.1:4242");
}

#[test]
fn an_old_version_is_told_what_it_needs() {
    let meta: Meta = serde_json::from_str(OLD).unwrap();
    let words = command(&meta, WINDOWS).join(" ").replace('\\', "/");
    assert_eq!(
        words,
        "java -Xmx2048M -Djdk.net.unixdomain.tmpdir=java/none -Djava.library.path=/d/natives -cp /d/libraries/a/lib/1/lib-1.jar;/d/versions/1.8/1.8.jar \
         Main --username Kit --accessToken secret --width 1280 --height 720"
    );
    assert!(!command(&meta, LINUX).join(" ").contains("unixdomain"));
    let shared = Shared::of(Path::new("/d"));
    let natives = |p| {
        meta.natives(&shared, p)
            .unwrap()
            .first()
            .map(|n| n.0.file_name().unwrap().to_owned())
    };
    assert_eq!(natives(WINDOWS).unwrap(), "n-64.jar");
    assert_eq!(natives(LINUX).unwrap(), "n-linux.jar");
    assert_eq!(natives(MAC), None);
    assert!(command(&meta, MAC).iter().any(|w| w.contains("mac-1.jar")));
}

#[test]
fn a_loader_replaces_libraries_and_adds_words() {
    let game: Meta = serde_json::from_str(OLD).unwrap();
    let loader: Meta = serde_json::from_str(
        r#"{"id":"x-loader","mainClass":"Knot","arguments":{"jvm":["-Dx=${library_directory}"],"game":[]},
        "libraries":[{"name":"a:lib:2","url":"https://maven.example/"},{"name":"b:server:1","clientreq":false}]}"#,
    )
    .unwrap();
    let words = command(&game.with(loader, LINUX), LINUX)
        .join(" ")
        .replace('\\', "/");
    assert!(
        words.contains("/d/libraries/a/lib/2/lib-2.jar:/d/versions/1.8/1.8.jar"),
        "{words}"
    );
    assert!(
        !words.contains("lib-1.jar") && !words.contains("server"),
        "{words}"
    );
    assert!(
        words.contains(" Knot --username Kit") && words.contains("-Dx=/d/libraries "),
        "{words}"
    );
}

#[test]
fn names_of_libraries_and_paths_of_others() {
    assert_eq!(maven("a.b:c:1").unwrap(), "a/b/c/1/c-1.jar");
    assert_eq!(maven("a.b:c:1:x@zip").unwrap(), "a/b/c/1/c-1-x.zip");
    assert!(maven("nonsense").is_err());
    let base = Path::new("base");
    assert!(inside(base, "mods/a b.jar").is_ok());
    for bad in [
        "",
        "../x",
        "a/../../x",
        "/etc/passwd",
        "C:/x",
        "a\\..\\x",
        "a//b",
        "mods/x.jar:hidden",
        "NUL",
        "mods/com1.txt",
        "a. ",
    ] {
        assert!(inside(base, bad).is_err(), "{bad}");
    }
}

/// Every version of Mojang's, on each system: nothing is left open and each has its files.
/// `VERSIONS=<folder of their files> cargo test -- --ignored`
#[test]
#[ignore]
fn every_version_has_a_command() {
    let mut count = 0;
    for entry in fs::read_dir(std::env::var("VERSIONS").unwrap()).unwrap() {
        let path = entry.unwrap().path();
        let meta: Meta =
            serde_json::from_slice(&fs::read(&path).unwrap()).unwrap_or_else(|e| panic!("{path:?}: {e}"));
        for platform in [WINDOWS, LINUX, MAC] {
            let words = command(&meta, platform).join(" ");
            assert!(!words.contains("${"), "{} on {}: {words}", meta.id, platform.os);
            assert!(words.contains("Kit") && words.contains("-cp "), "{}", meta.id);
            let files = meta.files(&Shared::of(Path::new("/d")), platform).unwrap();
            assert!(
                files
                    .iter()
                    .all(|f| f.sum.is_some() && f.url.starts_with("https://")),
                "{}",
                meta.id
            );
        }
        count += 1;
    }
    assert!(count > 900, "{count}");
}

/// Forge for 1.6 lists the libraries of the game again, but not where they are.
#[test]
fn a_library_that_a_loader_only_names() {
    let game: Meta = serde_json::from_str(OLD).unwrap();
    let loader: Meta = serde_json::from_str(
        r#"{"id":"x","libraries":[{"name":"a:lib:1"},{"name":"a:natives:1","natives":{"linux":"natives-linux"}},
        {"name":"c:own:3","natives":{"linux":"natives-linux"}}]}"#,
    )
    .unwrap();
    let files = game
        .with(loader, LINUX)
        .files(&Shared::of(Path::new("/d")), LINUX)
        .unwrap();
    let of = |end: &str| files.iter().filter(|f| f.path.ends_with(end)).collect::<Vec<_>>();
    // Mojang's own entry says more: its sum.
    assert!(of("lib-1.jar").len() == 1 && of("lib-1.jar")[0].sum.is_some());
    assert_eq!(of("n-linux.jar").len(), 1);
    let url = "https://libraries.minecraft.net/c/own/3/own-3-natives-linux.jar";
    assert_eq!(of("own-3-natives-linux.jar")[0].url, url);
}
