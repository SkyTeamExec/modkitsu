mod common;

use std::sync::{
    Arc,
    atomic::{AtomicBool, Ordering::Relaxed},
};

use common::{Answer, Request, ok, serve, status};
use modkitsu_core::{
    Result,
    auth::{Auth, Kind, Servers},
    secrets::Secrets,
};
use reqwest::Url;

/// Microsoft, Xbox and Mojang in one. `owned` is what Mojang says about the licence.
fn world(owned: &'static str, profile: bool) -> impl Fn(&Request) -> Answer {
    move |r| match r.path.as_str() {
        "/ms/token" if r.body.contains("code=good") || r.body.contains("refresh_token=renew") => {
            ok(r#"{"access_token":"ms","refresh_token":"renew","expires_in":1}"#)
        }
        "/ms/token" => status(400),
        "/xbox" => ok(r#"{"Token":"xbl","DisplayClaims":{"xui":[{"uhs":"77"}]}}"#),
        "/xsts" => ok(r#"{"Token":"xsts","DisplayClaims":{"xui":[{"uhs":"77"}]}}"#),
        "/mc/authentication/login_with_xbox" if r.body.contains("XBL3.0 x=77;xsts") => {
            ok(r#"{"access_token":"mc","expires_in":60}"#)
        }
        "/mc/minecraft/profile" if profile => ok(
            r#"{"id":"abc","name":"Kit","skins":[{"state":"ACTIVE","url":"http://textures.minecraft.net/a"}]}"#,
        ),
        "/mc/entitlements/mcstore" => ok(owned),
        _ => status(404),
    }
}

fn servers(at: &str) -> Servers {
    Servers {
        microsoft: format!("{at}/ms"),
        xbox: format!("{at}/xbox"),
        xsts: format!("{at}/xsts"),
        minecraft: format!("{at}/mc"),
    }
}

/// The browser of somebody who agrees, and of a page that guesses first.
fn browser(address: &str) -> Result<()> {
    let url = Url::parse(address).unwrap();
    let get = |name: &str| url.query_pairs().find(|(n, _)| n == name).unwrap().1.into_owned();
    assert_eq!(get("code_challenge_method"), "S256");
    let (back, state) = (
        get("redirect_uri").replace("localhost", "127.0.0.1"),
        get("state"),
    );
    tokio::spawn(async move {
        let forged = reqwest::get(format!("{back}/?state=guess&code=evil"))
            .await
            .unwrap();
        assert_eq!(forged.status(), 404);
        reqwest::get(format!("{back}/?state={state}&code=good"))
            .await
            .unwrap();
    });
    Ok(())
}

#[tokio::test]
async fn an_owner_signs_in_and_plays_later_without_a_connection() {
    let dir = tempfile::tempdir().unwrap();
    let (at, asked) = serve(world("", true)).await;
    let client = reqwest::Client::new();
    let auth = Auth::new(
        client.clone(),
        "id",
        servers(&at),
        dir.path(),
        Secrets::in_memory(),
    );
    let account = auth.sign_in(browser).await.unwrap();
    assert_eq!((account.name.as_str(), account.uuid.as_str()), ("Kit", "abc"));
    assert_eq!(account.skin, "https://textures.minecraft.net/a");
    assert!(asked.lock().unwrap()[0].body.contains("code_verifier="));
    assert!(!auth.player().await.unwrap().unchecked);

    let file = std::fs::read_to_string(dir.path().join("accounts.json")).unwrap();
    assert!(
        !file.contains("renew") && !file.contains("mc"),
        "no token in a file: {file}"
    );

    let secrets = Secrets::in_memory();
    secrets.set("abc", "renew");
    let away = Auth::new(client, "id", servers("http://127.0.0.1:1"), dir.path(), secrets);
    let player = away.player().await.unwrap();
    assert!(player.unchecked && player.account.name == "Kit");
    away.forget("abc").await.unwrap();
    assert!(away.player().await.is_err());
}

#[tokio::test]
async fn who_does_not_own_the_game_does_not_play() {
    for (owned, says) in [
        (r#"{"items":[]}"#, "does not own"),
        (
            r#"{"items":[{"name":"product_minecraft_bedrock"}]}"#,
            "does not own",
        ),
        (r#"{"items":[{"name":"game_minecraft"}]}"#, "has no name yet"),
    ] {
        let dir = tempfile::tempdir().unwrap();
        let (at, _) = serve(world(owned, false)).await;
        let auth = Auth::new(
            reqwest::Client::new(),
            "id",
            servers(&at),
            dir.path(),
            Secrets::in_memory(),
        );
        let problem = auth.sign_in(browser).await.unwrap_err().to_string();
        assert!(problem.contains(says), "{problem}");
        assert!(auth.accounts().all.is_empty());
        assert!(auth.player().await.is_err());
    }
}

/// A licence that was taken back, or a password that was changed, ends playing.
#[tokio::test]
async fn a_refused_renewal_is_no_missing_connection() {
    let dir = tempfile::tempdir().unwrap();
    let revoked = Arc::new(AtomicBool::new(false));
    let (now, usual) = (revoked.clone(), world("", true));
    let (at, _) = serve(move |r| if now.load(Relaxed) { status(400) } else { usual(r) }).await;
    let auth = Auth::new(
        reqwest::Client::new(),
        "id",
        servers(&at),
        dir.path(),
        Secrets::in_memory(),
    );
    auth.sign_in(browser).await.unwrap();
    revoked.store(true, Relaxed);
    // The token of the game had only a minute left, so it is renewed.
    assert!(
        auth.player()
            .await
            .unwrap_err()
            .to_string()
            .contains("Sign in again")
    );
}

#[tokio::test]
async fn the_account_of_modkitsu_can_be_the_active_one() {
    let dir = tempfile::tempdir().unwrap();
    let (url, _) = serve(world("", true)).await;
    let auth = Auth::new(
        reqwest::Client::new(),
        "id",
        servers(&url),
        dir.path(),
        Secrets::in_memory(),
    );
    let account = auth.sign_in(browser).await.unwrap();
    auth.choose(None).unwrap();
    assert_eq!(auth.accounts().active, None);
    assert_eq!(auth.accounts().all.len(), 1);
    // It does not own the game, so it does not start it.
    assert!(auth.player().await.is_err());
    auth.choose(Some("somebody".into())).unwrap();
    assert_eq!(auth.accounts().active, None);
    auth.choose(Some(account.uuid)).unwrap();
    assert!(auth.player().await.is_ok());
}

#[tokio::test]
async fn several_owners_are_kept_side_by_side() {
    let dir = tempfile::tempdir().unwrap();
    let second = Arc::new(AtomicBool::new(false));
    let (now, usual) = (second.clone(), world("", true));
    let (at, _) = serve(move |r| {
        if now.load(Relaxed) && r.path == "/mc/minecraft/profile" {
            ok(r#"{"id":"def","name":"Fox","skins":[]}"#)
        } else {
            usual(r)
        }
    })
    .await;
    let auth = Auth::new(
        reqwest::Client::new(),
        "id",
        servers(&at),
        dir.path(),
        Secrets::in_memory(),
    );
    auth.sign_in(browser).await.unwrap();
    second.store(true, Relaxed);
    auth.sign_in(browser).await.unwrap();
    let accounts = auth.accounts();
    let names: Vec<_> = accounts.all.iter().map(|a| (a.name.as_str(), a.kind)).collect();
    assert_eq!(names, [("Kit", Kind::Microsoft), ("Fox", Kind::Microsoft)]);
    assert_eq!(accounts.active.as_deref(), Some("def"));
    // Each is renewed with its own sign-in, which Mojang answers with its own profile.
    second.store(false, Relaxed);
    auth.choose(Some("abc".into())).unwrap();
    assert_eq!(auth.player().await.unwrap().account.name, "Kit");
}

#[tokio::test]
async fn playing_offline_needs_an_owner_and_never_a_token() {
    let dir = tempfile::tempdir().unwrap();
    let (at, asked) = serve(world("", true)).await;
    let auth = Auth::new(
        reqwest::Client::new(),
        "id",
        servers(&at),
        dir.path(),
        Secrets::in_memory(),
    );
    let notch = "b50ad385-829d-3141-a216-7e7d7539ba7f";
    let problem = auth.add_offline("Notch", notch).unwrap_err().to_string();
    assert!(problem.contains("Microsoft account that owns"), "{problem}");
    assert!(auth.accounts().all.is_empty());

    let owner = auth.sign_in(browser).await.unwrap();
    // Only what the game makes of a name, never a UUID that could be Mojang's.
    for (name, uuid) in [
        ("Notch", "b50ad385-829d-4141-a216-7e7d7539ba7f"),
        ("Notch", "abc"),
        ("No tch", notch),
        ("ab", notch),
    ] {
        assert!(auth.add_offline(name, uuid).is_err(), "{name} {uuid}");
    }
    let offline = auth.add_offline("Notch", notch).unwrap();
    assert_eq!(
        (offline.uuid.as_str(), offline.kind),
        ("b50ad385829d3141a2167e7d7539ba7f", Kind::Offline)
    );
    assert_eq!(auth.accounts().active.as_deref(), Some(offline.uuid.as_str()));

    let before = asked.lock().unwrap().len();
    let player = auth.player().await.unwrap();
    assert_eq!((player.account.name.as_str(), player.unchecked), ("Notch", false));
    assert_eq!(
        asked.lock().unwrap().len(),
        before,
        "an offline account asks Microsoft nothing"
    );
    assert!(auth.wear(vec![], false).await.is_err());

    // Another name takes its place; the owner stays.
    let other = "5f0e1f4ed8fb3f9c8b1b0c0f0a6b5a3e";
    auth.add_offline("Kitsune", other).unwrap();
    let kinds: Vec<_> = auth
        .accounts()
        .all
        .iter()
        .map(|a| (a.name.clone(), a.kind))
        .collect();
    assert_eq!(
        kinds,
        [("Kit".into(), Kind::Microsoft), ("Kitsune".into(), Kind::Offline)]
    );

    // Without an owner it does not play.
    auth.forget(&owner.uuid).await.unwrap();
    auth.choose(Some(other.into())).unwrap();
    let problem = auth.player().await.unwrap_err().to_string();
    assert!(problem.contains("needs a Microsoft account"), "{problem}");
}

#[test]
fn accounts_kept_before_offline_ones_are_microsoft() {
    let old: modkitsu_core::auth::Account =
        serde_json::from_str(r#"{"uuid":"abc","name":"Kit","checked":1}"#).unwrap();
    assert_eq!(old.kind, Kind::Microsoft);
}
