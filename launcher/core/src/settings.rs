use std::{fs, path::Path};

use serde::{Deserialize, Serialize};

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Theme {
    #[default]
    System,
    Light,
    Dark,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct Settings {
    pub theme: Theme,
    /// Whether closing the window leaves the launcher in the tray.
    pub tray: bool,
    /// Whether the window goes to the tray while the game is on.
    pub hide_in_game: bool,
    /// Whether a newer launcher is installed without asking, when this one starts.
    pub renew: bool,
    /// Whether Discord shows what is being played.
    pub discord: bool,
    /// Whether friends see that the launcher is open and what is played.
    pub appear: bool,
    /// Whether the desktop says so when a friend opens a world.
    pub notify: bool,
}

impl Default for Settings {
    fn default() -> Self {
        Self {
            theme: Theme::default(),
            tray: true,
            hide_in_game: true,
            renew: true,
            discord: true,
            // Nobody is seen who did not ask to be.
            appear: false,
            notify: true,
        }
    }
}

impl Settings {
    /// A file that is missing or broken gives the defaults: the launcher always starts.
    pub fn load(dir: &Path) -> Self {
        fs::read(dir.join("settings.json"))
            .ok()
            .and_then(|json| serde_json::from_slice(&json).ok())
            .unwrap_or_default()
    }

    pub fn save(&self, dir: &Path) -> crate::Result<()> {
        Ok(crate::write(
            &dir.join("settings.json"),
            &serde_json::to_vec_pretty(self)?,
        )?)
    }
}
