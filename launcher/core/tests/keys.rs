use std::{fs, path::PathBuf};

use modkitsu_core::{
    instance::{Instance, Instances},
    loader::Loader,
};
use serde_json::{Value, json};

struct Two {
    _dir: tempfile::TempDir,
    all: Instances,
}

impl Two {
    fn new() -> Self {
        let dir = tempfile::tempdir().unwrap();
        let all = Instances::new(dir.path());
        Self { _dir: dir, all }
    }
    fn make(&self, game: &str, loader: Loader, files: &[(&str, &str)]) -> (String, PathBuf) {
        let instance = Instance {
            name: format!("{loader:?} {game}"),
            game: game.into(),
            loader,
            ..Instance::default()
        };
        let id = self.all.create(instance).unwrap().id;
        let at = self.all.game(&id).unwrap();
        fs::create_dir_all(at.join("config")).unwrap();
        for (name, text) in files {
            fs::write(at.join(name), text).unwrap();
        }
        (id, at)
    }
}

#[test]
fn keys_of_the_game_and_of_mods_come_along_and_nothing_else() {
    let two = Two::new();
    let (from, _) = two.make(
        "1.21.4",
        Loader::Fabric,
        &[
            (
                "options.txt",
                "version:4189\r\nfov:1.0\r\nkey_key.forward:key.keyboard.up\r\nkey_key.voice_chat:key.keyboard.v\r\n",
            ),
            ("options.amecsapi.txt", "key_modifiers_key.sprint:1\n"),
            (
                "config/litematica.json",
                r#"{"Generic":{"a":1},"Hotkeys":{"openGuiMainMenu":{"keybind":{"keys":"N"}}}}"#,
            ),
            ("config/other.json", r#"{"keys":1}"#),
            ("config/list.json", "[1]"),
        ],
    );
    let (to, at) = two.make(
        "26.1",
        Loader::Fabric,
        &[
            (
                "options.txt",
                "version:4400\nlang:id_id\nkey_key.forward:key.keyboard.w\nkey_key.zoom:key.keyboard.c\n",
            ),
            (
                "config/litematica.json",
                r#"{"Generic":{"a":2},"Hotkeys":{"openGuiMainMenu":{"keybind":{"keys":"M"}}}}"#,
            ),
        ],
    );
    assert_eq!(two.all.copy_keys(&from, &to).unwrap(), 2);
    let read = |name: &str| fs::read_to_string(at.join(name)).unwrap();
    assert_eq!(
        read("options.txt"),
        "version:4400\nlang:id_id\nkey_key.zoom:key.keyboard.c\nkey_key.forward:key.keyboard.up\nkey_key.voice_chat:key.keyboard.v\n"
    );
    assert_eq!(read("options.amecsapi.txt"), "key_modifiers_key.sprint:1\n");
    assert_eq!(
        serde_json::from_str::<Value>(&read("config/litematica.json")).unwrap(),
        json!({"Generic": {"a": 2}, "Hotkeys": {"openGuiMainMenu": {"keybind": {"keys": "N"}}}})
    );
    assert!(!at.join("config/other.json").exists() && !at.join("config/list.json").exists());
}

#[test]
fn an_instance_that_never_ran_gets_a_file_that_the_game_reads_right() {
    let two = Two::new();
    let text =
        "version:2230\nfov:1.0\nkey_key.swapHands:key.keyboard.g\nkey_key.map:key.keyboard.m:CONTROL\n";
    let (from, _) = two.make("1.15.2", Loader::Forge, &[("options.txt", text)]);
    let (fabric, at) = two.make("1.21.4", Loader::Fabric, &[]);
    two.all.copy_keys(&from, &fabric).unwrap();
    assert_eq!(
        fs::read_to_string(at.join("options.txt")).unwrap(),
        "version:2230\nkey_key.swapHands:key.keyboard.g\nkey_key.swapOffhand:key.keyboard.g\n"
    );
    let (forge, at) = two.make("1.21.4", Loader::NeoForge, &[]);
    two.all.copy_keys(&from, &forge).unwrap();
    assert!(
        fs::read_to_string(at.join("options.txt"))
            .unwrap()
            .contains("key_key.map:key.keyboard.m:CONTROL\n")
    );
}

#[test]
fn keys_that_would_be_read_wrong_are_refused() {
    let two = Two::new();
    let (old, _) = two.make(
        "1.12.2",
        Loader::Forge,
        &[("options.txt", "key_key.forward:17\n")],
    );
    let (older, at_older) = two.make("1.8.9", Loader::Forge, &[]);
    let (new, at_new) = two.make(
        "1.13",
        Loader::Forge,
        &[("options.txt", "key_key.forward:key.keyboard.w\n")],
    );
    let (empty, _) = two.make("1.21.4", Loader::Fabric, &[("options.txt", "fov:1.0\n")]);
    assert!(
        two.all
            .copy_keys(&old, &new)
            .unwrap_err()
            .to_string()
            .contains("1.13")
    );
    assert!(
        two.all
            .copy_keys(&empty, &new)
            .unwrap_err()
            .to_string()
            .contains("no keys yet")
    );
    assert_eq!(
        fs::read_to_string(at_new.join("options.txt")).unwrap(),
        "key_key.forward:key.keyboard.w\n"
    );
    two.all.copy_keys(&old, &older).unwrap();
    assert_eq!(
        fs::read_to_string(at_older.join("options.txt")).unwrap(),
        "key_key.forward:17\n"
    );

    // Settings that cannot be read are left alone, and so is the rest.
    let hot = [
        ("options.txt", "key_key.a:key.keyboard.a\n"),
        ("config/minihud.json", r#"{"Hotkeys":{}}"#),
    ];
    let (from, _) = two.make("1.21.4", Loader::Fabric, &hot);
    let (to, at) = two.make("1.21.4", Loader::Fabric, &[("config/minihud.json", "{ half")]);
    assert!(two.all.copy_keys(&from, &to).is_err());
    assert!(!at.join("options.txt").exists());
}
