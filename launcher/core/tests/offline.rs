//! Playing offline: one name for each account of ModKitsu, for as long as ModKitsu signed for it.

use std::{fs, path::Path, time::Duration};

use base64::{Engine, prelude::BASE64_STANDARD};
use ed25519_dalek::{Signer, SigningKey};
use modkitsu_core::{
    auth::{Auth, Servers},
    launch::{AuthMode, Launch, LaunchAuth, Play},
    meta::{Meta, Platform, Shared},
    modkitsu::{Asked, ModKitsu},
    offline::{KEY, Lease, LeaseState, Offline, offline_uuid},
    secrets::Secrets,
};
use serde_json::{Value, json};
use tempfile::TempDir;

mod common;
use common::{Answer, ok, serve, status};

const ME: &str = "0198c0de-0000-7000-8000-000000000001";
const HANDLE: &str = "kitsune_fox";
const HANDLE_UUID: &str = "e8b6eae369683061a52a0cf5fc405a4c";

fn signer() -> SigningKey {
    SigningKey::from_bytes(&[7; 32])
}
fn key() -> String {
    BASE64_STANDARD.encode(signer().verifying_key().as_bytes())
}
fn now() -> u64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap()
        .as_secs()
}
fn signed(mut lease: Lease, by: &SigningKey) -> Lease {
    lease.signature = BASE64_STANDARD.encode(by.sign(lease.message().as_bytes()).to_bytes());
    lease
}
/// One that began a minute ago and ends in an hour.
fn lease() -> Lease {
    let lease = Lease {
        account_id: ME.into(),
        handle: HANDLE.into(),
        epoch: 1,
        issued_at: now() - 60,
        expires_at: now() + 3600,
        nonce: "n".into(),
        signature: String::new(),
    };
    signed(lease, &signer())
}

#[tokio::test]
async fn the_key_of_modkitsu_is_one_that_can_be_used() {
    let dir = tempfile::tempdir().unwrap();
    let site = ModKitsu {
        client: reqwest::Client::new(),
        site: "http://127.0.0.1:1".into(),
        secrets: Secrets::in_memory(),
    };
    let sync = Offline::new(dir.path(), KEY).sync(&site).await;
    assert_eq!(sync.unwrap_err().to_string(), "Sign in to ModKitsu first.");
}

/// A launcher on which `ME` is signed in to ModKitsu, next to an account that owns the game.
struct Computer {
    dir: TempDir,
    auth: Auth,
    site: ModKitsu,
    offline: Offline,
}
fn computer(url: &str) -> Computer {
    let dir = tempfile::tempdir().unwrap();
    let owner = json!({"active": null, "all": [{"uuid": "abc", "name": "Kit", "checked": 1}]});
    fs::write(dir.path().join("accounts.json"), owner.to_string()).unwrap();
    let nowhere = "http://127.0.0.1:1";
    let servers = Servers {
        microsoft: nowhere.into(),
        xbox: nowhere.into(),
        xsts: nowhere.into(),
        minecraft: nowhere.into(),
        profile: nowhere.into(),
        names: nowhere.into(),
        sessions: nowhere.into(),
    };
    let secrets = Secrets::in_memory();
    secrets.set("abc", "microsoft-secret");
    let auth = Auth::new(reqwest::Client::new(), "id", servers, dir.path(), secrets);
    let secrets = Secrets::in_memory();
    secrets.set("modkitsu", "token");
    secrets.set("modkitsu-session", "session");
    secrets.set("modkitsu-account", ME);
    let site = ModKitsu {
        client: reqwest::Client::new(),
        site: url.into(),
        secrets,
    };
    let offline = Offline::new(dir.path(), &key());
    Computer {
        dir,
        auth,
        site,
        offline,
    }
}
impl Computer {
    fn has(&self, lease: &Lease) {
        fs::write(self.file(), serde_json::to_vec(lease).unwrap()).unwrap();
    }
    fn file(&self) -> std::path::PathBuf {
        self.dir.path().join("offline-lease.json")
    }
    fn state(&self) -> Option<LeaseState> {
        self.offline.status(self.site.account().as_deref()).state
    }
    /// What the game would be started with, or why it is not.
    fn starts(&self) -> Result<Vec<String>, String> {
        let bound = self.offline.player(&self.auth, &self.site);
        let who = LaunchAuth::ModKitsuOfflineBound(Box::new(bound.map_err(|e| e.to_string())?));
        words(&who).map_err(|e| e.to_string())
    }
}
fn words(who: &LaunchAuth) -> modkitsu_core::Result<Vec<String>> {
    let meta: Meta = serde_json::from_str(
        r#"{"id":"1.8","type":"release","mainClass":"Main","libraries":[],
        "downloads":{"client":{"url":"u","sha1":"a","size":1}},
        "minecraftArguments":"--username ${auth_player_name} --uuid ${auth_uuid} --accessToken ${auth_access_token} --userType ${user_type}"}"#,
    )
    .unwrap();
    let shared = Shared::of(Path::new("/d"));
    let launch = Launch {
        meta: &meta,
        shared: &shared,
        platform: Platform {
            os: "linux",
            arch: "x86_64",
        },
        java: Path::new("java"),
        game: Path::new("/d/game"),
        natives: Path::new("/d/natives"),
        memory: 2048,
        java_args: &[],
        size: None,
        world: None,
        server: None,
        through: &[],
    };
    launch.command(&who.session()?)
}

#[test]
fn the_uuid_is_the_one_java_edition_makes_of_the_name() {
    // What a server with online-mode=false writes for this name.
    assert_eq!(offline_uuid("Notch"), "b50ad385829d3141a2167e7d7539ba7f");
    assert_eq!(offline_uuid(HANDLE), HANDLE_UUID);
    assert_eq!(offline_uuid(HANDLE), offline_uuid(HANDLE));
    assert_ne!(offline_uuid("notch"), offline_uuid("Notch"));
    for name in ["Notch", HANDLE, "abc"] {
        let uuid = offline_uuid(name);
        assert_eq!((uuid.len(), uuid.as_bytes()[12]), (32, b'3'), "version 3");
        assert!(b"89ab".contains(&uuid.as_bytes()[16]), "the variant of RFC 4122");
    }
}

#[tokio::test]
async fn the_game_gets_the_bound_name_and_no_token() {
    let computer = computer("http://127.0.0.1:1");
    computer.has(&lease());
    let status = computer.offline.status(Some(ME));
    assert_eq!(status.state, Some(LeaseState::Valid));
    assert_eq!(status.handle.as_deref(), Some(HANDLE));
    let words = computer.starts().unwrap();
    let after = |name: &str| {
        let at = words.iter().position(|w| w == name).unwrap();
        words[at + 1].as_str()
    };
    assert_eq!(after("--username"), HANDLE);
    assert_eq!(after("--uuid"), HANDLE_UUID);
    // The game refuses to start without the word, so it gets one that is worth nothing.
    assert_eq!(after("--accessToken"), "0");
    assert_eq!(after("--userType"), "legacy");
    assert!(!words.join(" ").contains("secret"));
}

#[tokio::test]
async fn without_a_valid_lease_the_game_does_not_start() {
    let computer = computer("http://127.0.0.1:1");
    assert_eq!(computer.state(), None);
    assert!(computer.starts().unwrap_err().contains("no offline name"));

    let changed = |change: fn(&mut Lease)| {
        let mut lease = lease();
        change(&mut lease);
        lease
    };
    let resigned = |change: fn(&mut Lease)| signed(changed(change), &signer());
    let cases = [
        (
            "just ended",
            resigned(|l| l.expires_at = now()),
            LeaseState::Expired,
        ),
        ("long ended", resigned(|l| l.expires_at = 1), LeaseState::Expired),
        (
            "a clock that was set back",
            resigned(|l| (l.issued_at, l.expires_at) = (now() + 3600, now() + 7200)),
            LeaseState::Expired,
        ),
        (
            "of somebody else",
            resigned(|l| l.account_id = "0198c0de-0000-7000-8000-000000000002".into()),
            LeaseState::AccountMismatch,
        ),
        (
            "of another key",
            signed(lease(), &SigningKey::from_bytes(&[8; 32])),
            LeaseState::InvalidSignature,
        ),
        (
            "without a signature",
            changed(|l| l.signature.clear()),
            LeaseState::InvalidSignature,
        ),
        // Each word of it is signed.
        (
            "another name",
            changed(|l| l.handle = "Notch".into()),
            LeaseState::InvalidSignature,
        ),
        (
            "a longer time",
            changed(|l| l.expires_at += 1),
            LeaseState::InvalidSignature,
        ),
        (
            "another start",
            changed(|l| l.issued_at += 1),
            LeaseState::InvalidSignature,
        ),
        (
            "another epoch",
            changed(|l| l.epoch += 1),
            LeaseState::InvalidSignature,
        ),
        (
            "another nonce",
            changed(|l| l.nonce = "m".into()),
            LeaseState::InvalidSignature,
        ),
        // Not even ModKitsu can give a name that the game does not take, or one that hides another line.
        (
            "a bad name",
            resigned(|l| l.handle = "a b".into()),
            LeaseState::InvalidSignature,
        ),
        (
            "two lines",
            resigned(|l| l.nonce = "n\n1".into()),
            LeaseState::InvalidSignature,
        ),
    ];
    for (what, lease, state) in cases {
        computer.has(&lease);
        assert_eq!(computer.state(), Some(state), "{what}");
        assert!(computer.starts().unwrap_err().contains("e-sync"), "{what}");
    }
    // A name that nobody signed for is not shown either.
    computer.has(&changed(|l| l.handle = "Notch".into()));
    assert_eq!(computer.offline.status(Some(ME)).handle, None);

    // Signed out, the name belongs to nobody here.
    computer.has(&lease());
    assert!(computer.starts().is_ok());
    computer.site.secrets.forget("modkitsu");
    assert_eq!(computer.state(), Some(LeaseState::AccountMismatch));
    assert!(computer.starts().is_err());
}

/// The same lease is in services/identity/offline_test.go, so that both agree on every byte of it.
#[test]
fn a_lease_of_the_server_is_genuine() {
    let given = r#"{"account_id":"0198c0de-0000-7000-8000-000000000001","handle":"kitsune_fox","epoch":1,"issued_at":1798400000,"expires_at":1799004800,"nonce":"n","signature":"uZrKD0xXKtypvzH6g/99oT5m5LQFeWXu35tr8XGNP4UxKGh6VUlHUtRRP6K1grx5YWJUt84silFmvXtR264MBg=="}"#;
    let theirs: Lease = serde_json::from_str(given).unwrap();
    assert_eq!(signed(theirs.clone(), &signer()), theirs);
    let computer = computer("http://127.0.0.1:1");
    computer.has(&theirs);
    // Until 3 January 2027, and what is not genuine has no name.
    let status = computer.offline.status(Some(ME));
    assert!(matches!(
        status.state,
        Some(LeaseState::Valid | LeaseState::Expired)
    ));
    assert_eq!(status.handle.as_deref(), Some(HANDLE));
}

#[tokio::test]
async fn a_build_without_a_key_trusts_no_lease() {
    let computer = computer("http://127.0.0.1:1");
    computer.has(&lease());
    for key in ["", "nonsense", "AAAA"] {
        let offline = Offline::new(computer.dir.path(), key);
        assert_eq!(offline.status(Some(ME)).state, Some(LeaseState::InvalidSignature));
        assert!(offline.player(&computer.auth, &computer.site).is_err());
        assert!(offline.sync(&computer.site).await.is_err());
    }
}

/// Installing can take longer than the lease does.
#[tokio::test]
async fn a_lease_that_ends_before_the_start_does_not_start() {
    let computer = computer("http://127.0.0.1:1");
    let mut short = lease();
    short.expires_at = now() + 2;
    computer.has(&signed(short, &signer()));
    let bound = computer.offline.player(&computer.auth, &computer.site).unwrap();
    let who = LaunchAuth::ModKitsuOfflineBound(Box::new(bound));
    assert!(words(&who).is_ok());
    tokio::time::sleep(Duration::from_millis(2100)).await;
    assert!(words(&who).is_err());
}

/// The lease says who somebody is at ModKitsu, not that they own the game.
#[tokio::test]
async fn a_lease_is_no_licence() {
    let computer = computer("http://127.0.0.1:1");
    computer.has(&lease());
    let accounts = computer.dir.path().join("accounts.json");
    // What a build between two releases kept for playing offline is no owner.
    let old = json!({"active": HANDLE_UUID, "all": [{"uuid": HANDLE_UUID, "name": HANDLE, "checked": 1, "kind": "offline"}]});
    for none in [json!({"all": []}), old] {
        fs::write(&accounts, none.to_string()).unwrap();
        let accounts = computer.auth.accounts();
        assert!(accounts.all.is_empty() && accounts.active.is_none());
        let problem = computer.starts().unwrap_err();
        assert!(problem.contains("Microsoft account that owns"), "{problem}");
    }
}

#[tokio::test]
async fn nobody_chooses_the_name_here() {
    let play = |asked: Value| serde_json::from_value::<Play>(asked);
    let good = play(json!({"id": "a", "mode": "offline"})).unwrap();
    assert_eq!((good.mode, good.world), (AuthMode::Offline, None));
    assert!(play(json!({"id": "a", "mode": "microsoft", "world": "w"})).is_ok());
    for more in [
        json!({"id": "a"}),
        json!({"id": "a", "mode": "anything"}),
        json!({"id": "a", "mode": ["offline", "offline"]}),
        json!({"id": "a", "mode": "offline", "handle": "Notch"}),
        json!({"id": "a", "mode": "offline", "username": "Notch"}),
        json!({"id": "a", "mode": "offline", "uuid": "b50ad385829d3141a2167e7d7539ba7f"}),
        json!({"id": "a", "mode": "offline", "accounts": [{"handle": "a"}, {"handle": "b"}]}),
    ] {
        assert!(play(more.clone()).is_err(), "{more}");
    }
    // Nor does a page through the API.
    let (url, heard) = serve(|_| ok("{}")).await;
    let computer = computer(&url);
    let asked = |method: &str, path: &str| Asked {
        method: method.into(),
        path: path.into(),
        query: String::new(),
        kind: "application/json".into(),
        body: br#"{"name":"Notch"}"#.to_vec(),
    };
    assert!(
        computer
            .site
            .ask(asked("PUT", "me/offline-player"))
            .await
            .is_err()
    );
    assert!(computer.site.ask(asked("PUT", "me/offline-lease")).await.is_err());
    assert!(heard.lock().unwrap().is_empty());
    assert!(computer.site.ask(asked("POST", "me/offline-lease")).await.is_ok());
}

/// ModKitsu, which gives the lease that `make` makes of a good one.
async fn site(make: impl Fn(Lease) -> Lease + Send + Sync + 'static) -> String {
    let answer = serve(move |r| match (r.method.as_str(), r.path.as_str()) {
        ("GET", "/v1/me") => ok(json!({"id": ME, "username": "kitsune"}).to_string()),
        ("POST", "/v1/me/offline-lease") => {
            assert_eq!(r.header("authorization"), Some("Bearer token"));
            let asked: Value = serde_json::from_str(&r.body).unwrap();
            assert_eq!(
                asked.as_object().unwrap().len(),
                1,
                "it asks for no name: {asked}"
            );
            let nonce = asked["nonce"].as_str().unwrap().to_owned();
            assert!(nonce.len() >= 32);
            let lease = make(Lease { nonce, ..lease() });
            ok(serde_json::to_vec(&lease).unwrap())
        }
        _ => status(404),
    });
    answer.await.0
}

#[tokio::test]
async fn a_sync_brings_a_lease_that_replaces_the_one_before() {
    let computer = computer(&site(|l| signed(l, &signer())).await);
    let mut old = lease();
    old.expires_at = 1;
    computer.has(&signed(old, &signer()));
    assert!(computer.starts().is_err());
    computer.offline.sync(&computer.site).await.unwrap();
    assert_eq!(computer.state(), Some(LeaseState::Valid));
    assert!(computer.starts().is_ok());

    // One place, also when another account signed in before.
    let other = Lease {
        account_id: "other".into(),
        epoch: 9,
        ..lease()
    };
    computer.has(&signed(other, &signer()));
    computer.offline.sync(&computer.site).await.unwrap();
    let kept: Lease = serde_json::from_slice(&fs::read(computer.file()).unwrap()).unwrap();
    assert_eq!((kept.account_id.as_str(), kept.epoch), (ME, 1));
}

#[tokio::test]
async fn an_answer_that_is_not_for_this_sync_is_not_kept() {
    type Make = fn(Lease) -> Lease;
    let cases: [(&str, Make); 5] = [
        ("replayed", |l| {
            signed(
                Lease {
                    nonce: "older".into(),
                    ..l
                },
                &signer(),
            )
        }),
        ("not signed", |l| l),
        ("of another key", |l| signed(l, &SigningKey::from_bytes(&[8; 32]))),
        ("of somebody else", |l| {
            signed(
                Lease {
                    account_id: "other".into(),
                    ..l
                },
                &signer(),
            )
        }),
        ("ended", |l| signed(Lease { expires_at: 1, ..l }, &signer())),
    ];
    for (what, make) in cases {
        let computer = computer(&site(make).await);
        assert!(computer.offline.sync(&computer.site).await.is_err(), "{what}");
        assert!(!computer.file().exists(), "{what}");
    }
    // An older epoch would bring back a name that was taken away.
    let computer = computer(&site(|l| signed(l, &signer())).await);
    let newer = signed(Lease { epoch: 2, ..lease() }, &signer());
    computer.has(&newer);
    assert!(computer.offline.sync(&computer.site).await.is_err());
    assert_eq!(computer.state(), Some(LeaseState::Valid));
    // Without a connection nothing changes, and nothing is prolonged.
    let mut away = computer;
    let broken = serve(|_| Answer {
        cut: Some(0),
        ..ok("{}")
    });
    away.site.site = broken.await.0;
    assert!(away.offline.sync(&away.site).await.is_err());
    let kept: Lease = serde_json::from_slice(&fs::read(away.file()).unwrap()).unwrap();
    assert_eq!(kept.expires_at, newer.expires_at);
}

/// The name of who used the launcher before is not for who signs in next, also when the connection
/// breaks before ModKitsu said who that is.
#[tokio::test]
async fn signing_in_again_does_not_take_over_a_lease() {
    let (url, _) = serve(|r| match r.path.as_str() {
        "/v1/auth/launcher/token" => Answer {
            cookie: Some("__Host-session=another; Path=/".into()),
            ..ok(r#"{"token":"of-another"}"#)
        },
        _ => Answer {
            cut: Some(0),
            ..ok("{}")
        },
    })
    .await;
    let computer = computer(&url);
    computer.has(&lease());
    assert!(computer.starts().is_ok());
    let browser = |address: &str| {
        let address = reqwest::Url::parse(address).unwrap();
        let of = |name: &str| {
            address
                .query_pairs()
                .find(|(k, _)| k == name)
                .unwrap()
                .1
                .into_owned()
        };
        let back = format!("http://127.0.0.1:{}/?code=c&state={}", of("port"), of("state"));
        tokio::spawn(async move { reqwest::get(back).await });
        Ok(())
    };
    assert!(computer.site.sign_in(browser).await.is_err());
    assert_eq!(computer.state(), Some(LeaseState::AccountMismatch));
    assert!(computer.starts().is_err());
}
