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

#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct Settings {
    pub theme: Theme,
    /// Whether the window goes away while the game is on.
    pub minimise: bool,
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
