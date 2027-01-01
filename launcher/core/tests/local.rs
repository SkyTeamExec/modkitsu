//! What happens with instances on this computer alone.

use std::{fs, path::Path};

use modkitsu_core::{
    content::Kind,
    instance::{Instance, Instances},
    loader::Loader,
    local,
};

fn put(path: &Path, what: &str) {
    fs::create_dir_all(path.parent().unwrap()).unwrap();
    fs::write(path, what).unwrap();
}

fn made(all: &Instances, mods: &[&str]) -> String {
    let id = all
        .create(Instance {
            name: "Mine".into(),
            game: "1.21.4".into(),
            loader: Loader::Fabric,
            ..Instance::default()
        })
        .unwrap()
        .id;
    for m in mods {
        put(&all.game(&id).unwrap().join("mods").join(m), m);
    }
    all.look(&id).unwrap();
    id
}

fn on(all: &Instances, id: &str) -> Vec<String> {
    all.look(id)
        .unwrap()
        .items
        .iter()
        .filter(|i| i.on)
        .map(|i| i.file.clone())
        .collect()
}

#[test]
fn a_copy_has_the_worlds_and_mods_and_a_name_of_its_own() {
    let dir = tempfile::tempdir().unwrap();
    let all = Instances::new(dir.path());
    let id = made(&all, &["a.jar"]);
    put(&all.game(&id).unwrap().join("saves/w/level.dat"), "w");
    put(&all.game(&id).unwrap().join("logs/latest.log"), "l");
    let copy = all.duplicate(&id).unwrap();
    assert_ne!(copy.id, id);
    assert_eq!(copy.name, "Mine (2)");
    assert_eq!(copy.items.len(), 1);
    assert!(all.game(&copy.id).unwrap().join("saves/w/level.dat").is_file());
    assert!(!all.game(&copy.id).unwrap().join("logs").exists());
    assert_eq!(copy.played, None);
}

#[test]
fn a_restore_point_brings_mods_and_settings_back() {
    let dir = tempfile::tempdir().unwrap();
    let all = Instances::new(dir.path());
    let id = made(&all, &["a.jar", "b.jar"]);
    let game = all.game(&id).unwrap();
    put(&game.join("config/a.toml"), "before");
    put(&game.join("saves/w/level.dat"), "world");
    all.restore_point(&id).unwrap();
    all.remove(&id, Kind::Mod, "a.jar").unwrap();
    put(&game.join("mods/c.jar"), "c");
    put(&game.join("config/a.toml"), "after");
    put(&game.join("saves/w/level.dat"), "played on");

    let points = all.restore_points(&id).unwrap();
    assert_eq!(points.len(), 1);
    all.restore(&id, points[0]).unwrap();
    assert_eq!(on(&all, &id), ["a.jar", "b.jar"]);
    assert_eq!(fs::read_to_string(game.join("config/a.toml")).unwrap(), "before");
    // Worlds are not part of it: what was played since stays.
    assert_eq!(
        fs::read_to_string(game.join("saves/w/level.dat")).unwrap(),
        "played on"
    );
    assert!(all.restore(&id, 1).is_err());

    for _ in 0..5 {
        all.restore_point(&id).unwrap();
    }
    assert_eq!(all.restore_points(&id).unwrap().len(), local::POINTS);
}

/// Whichever of the mods it is, halving finds it, and everything is on again afterwards.
#[test]
fn halving_finds_the_mod_that_breaks_the_game() {
    let dir = tempfile::tempdir().unwrap();
    let all = Instances::new(dir.path());
    let mods = ["a.jar", "b.jar", "c.jar", "d.jar", "e.jar", "f.jar", "g.jar"];
    let id = made(&all, &mods);
    all.switch(&id, Kind::Mod, "g.jar", false).unwrap();
    for bad in &mods[..6] {
        let mut step = all.bisect_start(&id).unwrap();
        let mut rounds = 0;
        let found = loop {
            if let Some(found) = step.found {
                break found;
            }
            let breaks = on(&all, &id).iter().any(|m| m == bad);
            step = all.bisect_answer(&id, breaks).unwrap();
            rounds += 1;
            assert!(rounds < 8);
        };
        assert_eq!(&found, bad);
        assert_eq!(on(&all, &id), mods[..6]);
        assert!(all.bisect(&id).unwrap().is_none());
    }
    all.bisect_start(&id).unwrap();
    all.bisect_stop(&id).unwrap();
    assert_eq!(on(&all, &id), mods[..6]);
}

#[test]
fn an_instance_moves_in_from_other_launchers() {
    let dir = tempfile::tempdir().unwrap();
    let all = Instances::new(&dir.path().join("ours"));
    let other = dir.path().join("other");

    let prism = other.join("prism");
    put(&prism.join("instance.cfg"), "[General]\nname=From Prism\n");
    put(
        &prism.join("mmc-pack.json"),
        r#"{"components":[{"uid":"net.minecraft","version":"1.21.4"},{"uid":"net.fabricmc.fabric-loader","version":"0.16.9"}]}"#,
    );
    put(&prism.join(".minecraft/mods/a.jar"), "a");
    put(&prism.join(".minecraft/saves/w/level.dat"), "w");
    put(&prism.join(".minecraft/options.txt"), "o");
    put(&prism.join(".minecraft/logs/latest.log"), "l");

    let curse = other.join("curse");
    put(
        &curse.join("minecraftinstance.json"),
        r#"{"name":"From Curse","gameVersion":"1.20.1","baseModLoader":{"name":"forge-47.2.0"}}"#,
    );
    put(&curse.join("mods/b.jar"), "b");

    let gd = other.join("gd");
    put(
        &gd.join("instance.json"),
        r#"{"name":"From GD","game_configuration":{"version":{"release":"1.21.1","modloaders":[{"type":"neoforge","version":"neoforge-21.1.77"}]}}}"#,
    );
    put(&gd.join("instance/mods/c.jar"), "c");

    for (from, name, game, loader, build, mods) in [
        (&prism, "From Prism", "1.21.4", Loader::Fabric, "0.16.9", "a.jar"),
        (&curse, "From Curse", "1.20.1", Loader::Forge, "47.2.0", "b.jar"),
        (&gd, "From GD", "1.21.1", Loader::NeoForge, "21.1.77", "c.jar"),
    ] {
        let made = local::bring(&all, from).unwrap();
        assert_eq!(
            (made.name.as_str(), made.game.as_str(), made.loader),
            (name, game, loader)
        );
        assert_eq!(made.build.as_deref(), Some(build));
        assert_eq!(on(&all, &made.id), [mods]);
        assert!(!all.game(&made.id).unwrap().join("logs").exists());
    }
    assert!(
        all.game("from-prism")
            .unwrap()
            .join("saves/w/level.dat")
            .is_file()
    );
    assert!(all.game("from-prism").unwrap().join("options.txt").is_file());
    assert!(local::bring(&all, &other).is_err());
}
