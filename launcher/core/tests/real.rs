//! The real game in Mojang's own demo, which needs no licence. Needs the internet, a screen and
//! about 1 GB. `TRY="26.4.1 vanilla, 1.21.4 fabric" cargo test --test real game -- --ignored --nocapture`

use std::{
    fs,
    path::PathBuf,
    sync::atomic::Ordering::Relaxed,
    time::{Duration, Instant},
};

use modkitsu_core::{
    content::{Query, Sites, Source},
    download::Progress,
    instance::{Installer, Instance, Instances},
    launch::{Launch, Session},
    loader::Loader,
    meta::{Platform, Shared},
};

#[tokio::test(flavor = "multi_thread")]
#[ignore]
async fn the_game_starts() {
    let dir = PathBuf::from(std::env::var("DATA").unwrap_or_else(|_| "target/try".into()));
    let dir = std::path::absolute(dir).unwrap();
    let (instances, client) = (Instances::new(&dir), reqwest::Client::new());
    let mut failed = Vec::new();
    for want in std::env::var("TRY").unwrap().split(',').map(str::trim) {
        let mut parts = want.split(' ');
        let game = parts.next().unwrap().to_owned();
        let loader = serde_json::from_value(parts.next().unwrap_or("vanilla").into()).unwrap();
        let build = parts.next().map(str::to_owned);
        let made = Instance {
            name: want.into(),
            game,
            loader,
            build,
            ..Instance::default()
        };
        let id = instances.create(made).unwrap().id;
        let progress = Progress::default();
        let installer = Installer {
            client: &client,
            dir: &dir,
            instances: &instances,
            progress: &progress,
        };
        let start = Instant::now();
        let instance = match installer.install(&id, false).await {
            Ok(instance) => instance,
            Err(problem) => {
                println!("{want}: {} failed: {problem}", progress.stage());
                failed.push(want.to_owned());
                continue;
            }
        };
        println!(
            "{want}: {:?} installed in {:.1?}",
            instance.build,
            start.elapsed()
        );
        let meta = instances.meta(&id).unwrap();
        let java = installer.java(&instance, &meta).await.unwrap();
        let (game, natives) = (
            instances.game(&id).unwrap(),
            instances.dir(&id).unwrap().join("natives"),
        );
        let launch = Launch {
            meta: &meta,
            shared: &Shared::of(&dir),
            platform: Platform::here(),
            java: &java,
            game: &game,
            natives: &natives,
            memory: 1536,
            java_args: &[],
            size: Some((854, 480)),
            world: None,
            server: None,
            through: &[],
        };
        let who = Session {
            name: "Player".into(),
            uuid: "0".repeat(32),
            token: "0".into(),
            user_type: "msa",
            demo: true,
        };
        let log = instances.log_file(&id).unwrap();
        let mut child = launch.start(&who, log.clone()).unwrap();
        let start = Instant::now();
        let ended = loop {
            tokio::time::sleep(Duration::from_millis(500)).await;
            let text = fs::read(&log)
                .map(|b| String::from_utf8_lossy(&b).into_owned())
                .unwrap_or_default();
            // Its pictures or sounds are loaded, so the title is next.
            let signs = [
                "atlas/particles.png",
                "atlas/gui.png",
                "textures/items.png",
                "textures-atlas",
                "Starting up SoundSystem",
                "FML will not run in demo mode",
            ];
            if signs.iter().any(|w| text.contains(w)) {
                break Ok(text);
            }
            if child.try_wait().unwrap().is_some() || start.elapsed() > Duration::from_secs(75) {
                break Err(text);
            }
        };
        match ended {
            Ok(text) => {
                println!("{want}: started in {:.1?}", start.elapsed());
                tokio::time::sleep(Duration::from_secs(8)).await;
                let shot = dir.join(format!("{id}.png"));
                let _ = std::process::Command::new("import")
                    .args(["-window", "root"])
                    .arg(shot)
                    .status();
                // Old Forge gets this far and then does not want the demo.
                let refused = text.contains("FML will not run in demo mode");
                if !refused && child.try_wait().unwrap().is_some() {
                    println!("{want}: ended by itself");
                    failed.push(want.to_owned());
                }
            }
            Err(text) => {
                let lines: Vec<&str> = text.lines().rev().take(25).collect();
                println!(
                    "{want}: did not start\n{}",
                    lines.into_iter().rev().collect::<Vec<_>>().join("\n")
                );
                failed.push(want.to_owned());
            }
        }
        let _ = child.kill().await;
        assert!(
            progress.done.load(Relaxed) >= progress.total.load(Relaxed),
            "{want}: counted wrong"
        );
    }
    assert!(failed.is_empty(), "{failed:?}");
}

/// Mods of the other sites, through a ModKitsu that has a CurseForge key.
/// `SITE=http://localhost:8080 cargo test --test real mods -- --ignored --nocapture`
#[tokio::test]
#[ignore]
async fn mods_of_the_real_sites() {
    let dir = tempfile::tempdir().unwrap();
    let (instances, progress) = (Instances::new(dir.path()), Progress::default());
    let sites = Sites {
        client: reqwest::Client::new(),
        modkitsu: std::env::var("SITE").unwrap(),
    };
    let made = Instance {
        name: "Real".into(),
        game: "1.21.1".into(),
        loader: Loader::Fabric,
        ..Instance::default()
    };
    let id = instances.create(made).unwrap().id;
    for (words, from) in [
        ("sodium", Source::Modrinth),
        // Needs Sodium, which is there from the other site.
        ("reese's sodium options", Source::CurseForge),
        // Needs a library that is not there.
        ("journeymap", Source::CurseForge),
        ("mod menu", Source::CurseForge),
        // The same from the other site takes its place.
        ("mod menu", Source::Modrinth),
    ] {
        let query = Query {
            words: words.into(),
            game: Some("1.21.1".into()),
            loaders: vec!["fabric".into()],
            ..Query::default()
        };
        let start = Instant::now();
        let found = sites.search(&query).await.unwrap();
        assert!(found.away.is_empty(), "{:?} do not answer", found.away);
        let first = found
            .items
            .iter()
            .find(|p| p.title.to_lowercase().replace('’', "'").starts_with(words))
            .unwrap();
        println!("{words}: {:?} in {:.1?}", first.sources, start.elapsed());
        let at = first.sources.iter().find(|s| s.source == from).unwrap();
        let plan = sites
            .plan(from, &at.id, None, &instances.look(&id).unwrap())
            .await
            .unwrap();
        let now = instances.add(&sites.client, &id, plan, &progress).await.unwrap();
        for item in &now.items {
            println!("  {:?} {} {}", item.source, item.title, item.file);
        }
    }
    let now = instances.look(&id).unwrap();
    for (n, item) in now.items.iter().enumerate() {
        assert_eq!(item.sha512.len(), 128);
        assert!(
            !now.items[..n].iter().any(|i| i.title == item.title),
            "{} twice",
            item.title
        );
    }
    let updates = sites.updates(&now).await.unwrap();
    assert!(updates.is_empty(), "everything is the newest");
}
