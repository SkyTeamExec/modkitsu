//! Playing offline as the one name that ModKitsu bound to an account: alone, on a LAN and on servers with
//! `online-mode=false`. ModKitsu signs for the name for a while, and then has to be asked again.
//! That says who somebody is at ModKitsu and not that they own the game, which `auth` has to have seen here.

use std::{
    fs,
    path::{Path, PathBuf},
};

use base64::{Engine, prelude::BASE64_STANDARD};
use ed25519_dalek::{Signature, VerifyingKey};
use md5::{Digest, Md5};
use serde::{Deserialize, Serialize};

use crate::{Result, auth::Auth, launch::Session, loopback::random, modkitsu::ModKitsu, now, said};

/// What <https://modkitsu.my.id> signs with, its public half: `identity` logs it when it starts. No secret.
pub const KEY: &str = "hWEvjr0LaIKueMmfTe6ZErGgpEFfpk+H7LRu5x1Q+a8=";

/// How far the clock here may be behind that of ModKitsu.
const DRIFT: u64 = 300;

/// What ModKitsu signed: this account plays offline as `handle` until `expires_at`. Times are in seconds
/// since 1970.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Lease {
    pub account_id: String,
    pub handle: String,
    /// Goes up when the handle changes or older leases should no longer count.
    pub epoch: u64,
    pub issued_at: u64,
    pub expires_at: u64,
    /// Of the question that this answers.
    pub nonce: String,
    /// Ed25519 over `message()`, in base64.
    pub signature: String,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum LeaseState {
    Valid,
    Expired,
    AccountMismatch,
    InvalidSignature,
}

impl LeaseState {
    fn check(self) -> Result<()> {
        match self {
            Self::Valid => Ok(()),
            Self::Expired => {
                said("Your offline name has to be confirmed again. Re-sync with ModKitsu to play offline.")
            }
            Self::AccountMismatch => said(
                "The offline name here is not of the ModKitsu account that is signed in. Re-sync with ModKitsu to play offline.",
            ),
            Self::InvalidSignature => said(
                "The offline name here was not signed by ModKitsu. Re-sync with ModKitsu to play offline.",
            ),
        }
    }
}

/// The UUID, without dashes, that the game and servers with `online-mode=false` make of a name: Java's
/// `UUID.nameUUIDFromBytes("OfflinePlayer:" + name)`. It is of version 3; Mojang's are of version 4.
pub fn offline_uuid(handle: &str) -> String {
    let mut bytes: [u8; 16] = Md5::digest(format!("OfflinePlayer:{handle}")).into();
    bytes[6] = bytes[6] & 0x0f | 0x30;
    bytes[8] = bytes[8] & 0x3f | 0x80;
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

impl Lease {
    /// The words that are signed, each on its own line.
    pub fn message(&self) -> String {
        format!(
            "modkitsu-offline-lease-v1\n{}\n{}\n{}\n{}\n{}\n{}",
            self.account_id, self.handle, self.epoch, self.issued_at, self.expires_at, self.nonce
        )
    }

    /// Whether ModKitsu signed for a name that the game takes. No word can hide another line in it.
    fn genuine(&self, key: Option<&VerifyingKey>) -> bool {
        let plain = |word: &str| {
            word.bytes()
                .all(|b| b.is_ascii_alphanumeric() || b == b'-' || b == b'_')
        };
        let signature = BASE64_STANDARD.decode(&self.signature).ok();
        let signature = signature.and_then(|s| Signature::from_slice(&s).ok());
        let (Some(key), Some(signature)) = (key, signature) else {
            return false;
        };
        (3..=16).contains(&self.handle.len())
            && plain(&self.handle)
            && !self.handle.contains('-')
            && plain(&self.account_id)
            && plain(&self.nonce)
            && key.verify_strict(self.message().as_bytes(), &signature).is_ok()
    }

    /// `account` is the one of ModKitsu that is signed in here.
    fn state(&self, key: Option<&VerifyingKey>, account: Option<&str>) -> LeaseState {
        let now = now();
        if !self.genuine(key) {
            LeaseState::InvalidSignature
        } else if account != Some(self.account_id.as_str()) {
            LeaseState::AccountMismatch
        // ponytail: a clock set back to within the lease is not noticed. A time that only grows, kept in
        // the store of the system, would make that harder.
        } else if now >= self.expires_at || now + DRIFT < self.issued_at {
            LeaseState::Expired
        } else {
            LeaseState::Valid
        }
    }
}

/// What a page may know of the lease.
#[derive(Clone, Debug, Serialize)]
pub struct Status {
    /// None where there is no lease yet.
    pub state: Option<LeaseState>,
    /// Only one that ModKitsu gave to who is signed in.
    pub handle: Option<String>,
    pub expires_at: Option<u64>,
}

/// Somebody who plays offline. Only made here, and their lease is looked at again at the start.
#[derive(Clone, Debug)]
pub struct ModKitsuOfflineBound {
    pub account_id: String,
    pub handle: String,
    pub uuid_v3: String,
    lease: Lease,
    key: Option<VerifyingKey>,
}

impl ModKitsuOfflineBound {
    pub(crate) fn session(&self) -> Result<Session> {
        self.lease
            .state(self.key.as_ref(), Some(&self.account_id))
            .check()?;
        Ok(Session {
            name: self.handle.clone(),
            uuid: self.uuid_v3.clone(),
            // The game wants a word here. No token of Microsoft or Mojang ever comes this way.
            token: "0".into(),
            user_type: "legacy",
            demo: false,
        })
    }
}

/// The one lease that is kept here.
pub struct Offline {
    file: PathBuf,
    key: Option<VerifyingKey>,
}

impl Offline {
    /// `key` is the public key of ModKitsu, 32 bytes in base64. Without a good one no lease counts.
    pub fn new(dir: &Path, key: &str) -> Self {
        let bytes = BASE64_STANDARD.decode(key).ok();
        let bytes = bytes.and_then(|b| <[u8; 32]>::try_from(b).ok());
        Self {
            file: dir.join("offline-lease.json"),
            key: bytes.and_then(|b| VerifyingKey::from_bytes(&b).ok()),
        }
    }

    fn lease(&self) -> Option<Lease> {
        serde_json::from_slice(&fs::read(&self.file).ok()?).ok()
    }

    pub fn status(&self, account: Option<&str>) -> Status {
        let lease = self.lease();
        let state = lease.as_ref().map(|l| l.state(self.key.as_ref(), account));
        let ours = lease.filter(|_| matches!(state, Some(LeaseState::Valid | LeaseState::Expired)));
        Status {
            state,
            expires_at: ours.as_ref().map(|l| l.expires_at),
            handle: ours.map(|l| l.handle),
        }
    }

    /// Asks ModKitsu for the name of who is signed in. It takes the place of the one before.
    pub async fn sync(&self, site: &ModKitsu) -> Result<()> {
        if self.key.is_none() {
            return said("This build of the launcher cannot check offline names of ModKitsu.");
        }
        let Some(me) = site.me().await? else {
            return said("Sign in to ModKitsu first.");
        };
        let nonce = random()?;
        let lease = site.offline_lease(&nonce).await?;
        if lease.nonce != nonce {
            return said("ModKitsu gave an answer to another question. Try again.");
        }
        match lease.state(self.key.as_ref(), Some(&me.id)) {
            LeaseState::Valid => (),
            LeaseState::Expired => {
                return said("The time of this computer seems to be wrong. Correct it, then re-sync.");
            }
            _ => return said("ModKitsu gave an offline name that cannot be used."),
        }
        let newer = |old: &Lease| {
            old.genuine(self.key.as_ref()) && old.account_id == me.id && old.epoch > lease.epoch
        };
        if self.lease().as_ref().is_some_and(newer) {
            return said("ModKitsu gave an offline name that is older than the one here.");
        }
        Ok(crate::write(&self.file, &serde_json::to_vec_pretty(&lease)?)?)
    }

    /// Who plays offline now, if ModKitsu still signs for them and an account here owns the game.
    pub fn player(&self, auth: &Auth, site: &ModKitsu) -> Result<ModKitsuOfflineBound> {
        if !auth.owned() {
            return said(
                "Playing offline needs a Microsoft account that owns Minecraft: Java Edition here too.",
            );
        }
        let Some(lease) = self.lease() else {
            return said("There is no offline name here yet. Sync with ModKitsu to get yours.");
        };
        lease
            .state(self.key.as_ref(), site.account().as_deref())
            .check()?;
        Ok(ModKitsuOfflineBound {
            account_id: lease.account_id.clone(),
            handle: lease.handle.clone(),
            uuid_v3: offline_uuid(&lease.handle),
            lease,
            key: self.key,
        })
    }
}
