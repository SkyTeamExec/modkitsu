//! Where secrets are kept: the store of the system, never a file of ours.

use std::{collections::HashMap, sync::Mutex};

const SERVICE: &str = "ModKitsu Launcher";

/// What the store of the system refuses is kept until the launcher closes; then people sign in again.
#[derive(Default)]
pub struct Secrets {
    kept: Mutex<HashMap<String, String>>,
    /// Tests must not touch the store of whoever runs them.
    only_memory: bool,
}

impl Secrets {
    pub fn in_memory() -> Self {
        Self {
            only_memory: true,
            ..Self::default()
        }
    }

    fn entry(&self, name: &str) -> Option<keyring::Entry> {
        if self.only_memory {
            None
        } else {
            keyring::Entry::new(SERVICE, name).ok()
        }
    }

    pub fn get(&self, name: &str) -> Option<String> {
        if let Some(value) = self.kept.lock().ok()?.get(name) {
            return Some(value.clone());
        }
        let bytes = self.entry(name)?.get_secret().ok()?;
        let value = String::from_utf8(bytes).ok()?;
        self.kept.lock().ok()?.insert(name.to_owned(), value.clone());
        Some(value)
    }

    pub fn set(&self, name: &str, value: &str) {
        if let Ok(mut kept) = self.kept.lock() {
            kept.insert(name.to_owned(), value.to_owned());
        }
        // As bytes: as text, Windows would need twice the room and has only 2560 bytes.
        if let Some(entry) = self.entry(name) {
            let _ = entry.set_secret(value.as_bytes());
        }
    }

    pub fn forget(&self, name: &str) {
        if let Ok(mut kept) = self.kept.lock() {
            kept.remove(name);
        }
        if let Some(entry) = self.entry(name) {
            let _ = entry.delete_credential();
        }
    }
}
