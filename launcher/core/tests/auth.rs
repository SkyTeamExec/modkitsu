mod common;

use std::sync::{
    Arc,
    atomic::{AtomicBool, Ordering::Relaxed},
};

use common::{Answer, Request, ok, serve, status};
use modkitsu_core::{
    Result,
    auth::{Auth, Servers},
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
        "/mc/friends" => ok(
            r#"{"friends":[{"profileId":"2","name":"zed"},{"profileId":"1","name":"Amy"}],
                "incomingRequests":[{"profileId":"3","name":"bo"}],"outgoingRequests":[],"empty":false}"#,
        ),
        "/names/users/profiles/minecraft/Kit" => {
            ok(r#"{"id":"0123456789abcdef0123456789abcdef","name":"Kit"}"#)
        }
        "/sessions/session/minecraft/profile/0123456789abcdef0123456789abcdef" => ok(
            // {"textures":{"SKIN":{"url":"http://textures.minecraft.net/texture/1","metadata":{"model":"slim"}}}}
            r#"{"properties":[{"name":"textures","value":"eyJ0ZXh0dXJlcyI6eyJTS0lOIjp7InVybCI6Imh0dHA6Ly90ZXh0dXJlcy5taW5lY3JhZnQubmV0L3RleHR1cmUvMSIsIm1ldGFkYXRhIjp7Im1vZGVsIjoic2xpbSJ9fX19"}]}"#,
        ),
        path if path.starts_with("/profile/users/me/profile/settings") => ok(
            r#"{"profileUsers":[{"settings":[{"id":"GameDisplayPicRaw","value":"http://images-eds-ssl.xboxlive.com/p"}]}]}"#,
        ),
        _ => status(404),
    }
}

fn servers(at: &str) -> Servers {
    Servers {
        microsoft: format!("{at}/ms"),
        xbox: format!("{at}/xbox"),
        xsts: format!("{at}/xsts"),
        minecraft: format!("{at}/mc"),
        profile: format!("{at}/profile"),
        names: format!("{at}/names"),
        sessions: format!("{at}/sessions"),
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
    assert_eq!(account.picture, "https://images-eds-ssl.xboxlive.com/p");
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
async fn a_cape_that_mojang_gave_is_put_on_and_taken_off() {
    let dir = tempfile::tempdir().unwrap();
    let usual = world("", true);
    let (at, asked) = serve(move |r| {
        let state = match (r.method.as_str(), r.path.as_str()) {
            ("PUT", "/mc/minecraft/profile/capes/active") if r.body == r#"{"capeId":"c1"}"# => "ACTIVE",
            ("DELETE", "/mc/minecraft/profile/capes/active") => "INACTIVE",
            _ => return usual(r),
        };
        ok(format!(
            r#"{{"id":"abc","name":"Kit","capes":[{{"id":"c1","state":"{state}","alias":"Vanilla","url":"http://textures.minecraft.net/c"}}]}}"#
        ))
    })
    .await;
    let auth = Auth::new(
        reqwest::Client::new(),
        "id",
        servers(&at),
        dir.path(),
        Secrets::in_memory(),
    );
    assert!(auth.wear_cape(Some("c1")).await.is_err(), "nobody is signed in");
    assert!(auth.sign_in(browser).await.unwrap().capes.is_empty());
    let cape = auth.wear_cape(Some("c1")).await.unwrap().capes.remove(0);
    assert!(cape.active && cape.name == "Vanilla");
    assert_eq!(cape.url, "https://textures.minecraft.net/c");
    assert!(!auth.wear_cape(None).await.unwrap().capes[0].active);
    assert!(!auth.accounts().all[0].capes[0].active, "it is kept");
    let asked = asked.lock().unwrap();
    assert!(asked.last().unwrap().header("authorization").is_some());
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
    let names: Vec<_> = accounts.all.iter().map(|a| a.name.as_str()).collect();
    assert_eq!(names, ["Kit", "Fox"]);
    assert_eq!(accounts.active.as_deref(), Some("def"));
    // Each is renewed with its own sign-in, which Mojang answers with its own profile.
    second.store(false, Relaxed);
    auth.choose(Some("abc".into())).unwrap();
    assert_eq!(auth.player().await.unwrap().account.name, "Kit");
}

#[tokio::test]
async fn the_skin_of_a_player_comes_from_their_name() {
    let dir = tempfile::tempdir().unwrap();
    let (at, asked) = serve(world("", true)).await;
    let auth = Auth::new(
        reqwest::Client::new(),
        "id",
        servers(&at),
        dir.path(),
        Secrets::in_memory(),
    );
    let worn = auth.player_skin("Kit").await.unwrap();
    assert!(worn.slim && worn.url == "https://textures.minecraft.net/texture/1");
    let before = asked.lock().unwrap().len();
    assert!(auth.player_skin("../x").await.is_err());
    assert_eq!(asked.lock().unwrap().len(), before);
    assert!(auth.player_skin("Nobody").await.is_err());
}

#[tokio::test]
async fn friends_of_the_game_are_those_of_every_microsoft_account() {
    let dir = tempfile::tempdir().unwrap();
    let (at, asked) = serve(world("", true)).await;
    let client = reqwest::Client::new();
    let auth = Auth::new(client, "id", servers(&at), dir.path(), Secrets::in_memory());
    assert!(auth.friends().await.unwrap().is_empty());
    auth.sign_in(browser).await.unwrap();

    let friends = auth.friends().await.unwrap();
    let seen: Vec<_> = friends
        .iter()
        .map(|f| (f.name.as_str(), f.via.as_str()))
        .collect();
    assert_eq!(seen, [("Amy", "Kit"), ("zed", "Kit")]);
    // It only reads.
    let asked = asked.lock().unwrap();
    let of_friends: Vec<_> = asked.iter().filter(|r| r.path == "/mc/friends").collect();
    assert_eq!(of_friends.len(), 1);
    assert_eq!(of_friends[0].method, "GET");
    assert_eq!(of_friends[0].header("authorization"), Some("Bearer mc"));
}
