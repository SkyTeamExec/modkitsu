//! A whole life on a running ModKitsu, whose address is written to a file for somebody to open and allow:
//! `SITE=http://localhost:8080 SKIN=skin.png ADDRESS=address.txt cargo test --test modkitsu -- --ignored`

use std::{env, fs};

use futures_util::{SinkExt, StreamExt};
use modkitsu_core::{
    download::small,
    modkitsu::{Asked, Heard, Lines, ModKitsu},
    secrets::Secrets,
};
use serde_json::{Value, json};
use tokio_tungstenite::tungstenite::{Message, protocol::CloseFrame};

mod common;
use common::{Answer, ok, serve, status};

async fn signed_in(site: String, session: bool) -> ModKitsu {
    let secrets = Secrets::in_memory();
    secrets.set("modkitsu", "token");
    if session {
        secrets.set("modkitsu-session", "secret");
    }
    ModKitsu {
        client: reqwest::Client::new(),
        site,
        secrets,
    }
}
fn asked(method: &str, path: &str, body: Value) -> Asked {
    let (path, query) = path.split_once('?').unwrap_or((path, ""));
    Asked {
        method: method.into(),
        path: path.into(),
        query: query.into(),
        kind: "application/json".into(),
        body: if body.is_null() {
            vec![]
        } else {
            body.to_string().into()
        },
    }
}
const SESSION: &str = "modkitsu-session";

#[tokio::test]
async fn changes_go_out_like_from_the_site() {
    let (url, heard) = serve(|r| match (r.method.as_str(), r.path.as_str()) {
        ("GET", "/v1/me") => ok(r#"{"csrf_token":"proof"}"#),
        ("PATCH", "/v1/me") => ok(&r.body[..]),
        ("PUT", "/v1/projects/p-1/follow") => status(204),
        ("GET", "/v1/projects?id=a&id=b%26x%3D1") => ok(r#"{"items":[]}"#),
        _ => status(404),
    })
    .await;
    let site = signed_in(url, true).await;
    let name = json!({"username": "fox"});
    let renamed = site.ask(asked("PATCH", "me", name.clone())).await.unwrap();
    assert_eq!((renamed.status, renamed.body), (200, name.to_string()));
    let followed = site.ask(asked("PUT", "projects/p-1/follow", Value::Null)).await;
    assert_eq!(followed.unwrap().status, 204);
    let listed = site
        .ask(asked("GET", "projects?id=a&id=b%26x%3D1", Value::Null))
        .await;
    assert_eq!(listed.unwrap().status, 200);
    for request in heard.lock().unwrap().iter() {
        assert_eq!(request.header("cookie"), Some("__Host-session=secret"));
        assert_eq!(request.header("authorization"), None);
        let proof = (request.method != "GET").then_some("proof");
        assert_eq!(request.header("x-csrf-token"), proof);
    }
}

#[tokio::test]
async fn only_what_is_listed_can_be_asked_for() {
    let (url, heard) = serve(|_| ok("{}")).await;
    let site = signed_in(url, true).await;
    for (method, path) in [
        ("GET", "admin/users"),
        ("POST", "moderation/projects/p/decisions"),
        ("GET", "moderation/queue"),
        ("PUT", "me"),
        ("POST", "me/accounts/github"),
        ("DELETE", "auth/session"),
        // The launcher asks for these itself.
        ("POST", "servers/s/relay-ticket"),
        ("GET", "servers/s/files/content"),
        ("GET", "admin/fleet/relays"),
        ("DELETE", "collections/"),
        ("DELETE", "collections/.."),
        ("DELETE", "collections/../me"),
        ("DELETE", "collections/a%2fb"),
        ("DELETE", "collections/é"),
        ("GET", "/me"),
        ("GET", ""),
    ] {
        let refused = site.ask(asked(method, path, Value::Null)).await;
        assert!(refused.is_err(), "{method} {path}");
    }
    assert!(heard.lock().unwrap().is_empty());
}

#[tokio::test]
async fn the_pages_of_servers_can_do_all_they_offer() {
    let (url, heard) = serve(|_| ok("{}")).await;
    let site = signed_in(url, true).await;
    let mut wanted = vec![
        ("GET", "content/search"),
        ("GET", "content/skins"),
        ("GET", "me/plan"),
        ("POST", "me/server-invitations/i/accept"),
        ("DELETE", "me/server-invitations/i"),
        ("POST", "nodes/enrollments"),
        ("GET", "servers/s/content/updates"),
        ("POST", "servers/s/console"),
        ("POST", "servers/s/files"),
        ("POST", "servers/s/power"),
        ("POST", "servers/s/reinstall"),
        ("POST", "servers/s/content"),
    ];
    for path in [
        "nodes/n",
        "servers/s",
        "nodes/n/members/m",
        "servers/s/members/m",
        "servers/s/content",
    ] {
        wanted.extend([("PATCH", path), ("DELETE", path)]);
    }
    for path in ["nodes/n/members", "servers/s/members"] {
        wanted.extend([("GET", path), ("POST", path)]);
    }
    for (method, path) in &wanted {
        let answer = site.ask(asked(method, path, Value::Null)).await;
        assert!(answer.is_ok(), "{method} {path}");
    }
    // Before each change it asks who is signed in, for the proof that goes along.
    let heard = heard.lock().unwrap();
    let asked: Vec<_> = heard.iter().filter(|r| r.path != "/v1/me").collect();
    assert_eq!(asked.len(), wanted.len());
}

#[tokio::test]
async fn a_second_step_brings_another_session() {
    let (url, heard) = serve(|r| match (r.method.as_str(), r.path.as_str()) {
        ("GET", "/v1/me") if r.header("cookie") == Some("__Host-session=secret") => {
            ok(r#"{"mfa_required":true,"csrf_token":"proof"}"#)
        }
        ("GET", "/v1/me") => ok(r#"{"csrf_token":"other"}"#),
        ("POST", "/v1/auth/mfa") => Answer {
            cookie: Some("__Host-session=whole; Path=/; HttpOnly".into()),
            ..ok(r#"{"csrf_token":"other"}"#)
        },
        ("DELETE", "/v1/me") => Answer {
            cookie: Some("__Host-session=; Path=/; Max-Age=0".into()),
            ..status(204)
        },
        _ => status(403),
    })
    .await;
    let site = signed_in(url, true).await;
    let code = json!({"code": "123456"});
    assert_eq!(
        site.ask(asked("POST", "auth/mfa", code)).await.unwrap().status,
        200
    );
    assert_eq!(site.secrets.get(SESSION).as_deref(), Some("whole"));
    // The account is deleted, and with it all that this launcher knew of it.
    site.ask(asked("DELETE", "me", Value::Null)).await.unwrap();
    assert_eq!(
        heard.lock().unwrap().last().unwrap().header("x-csrf-token"),
        Some("other")
    );
    assert!(site.secrets.get(SESSION).is_none() && site.secrets.get("modkitsu").is_none());
}

#[tokio::test]
async fn servers_are_run_like_from_the_site() {
    let (url, heard) = serve(|r| match (r.method.as_str(), r.path.as_str()) {
        ("GET", "/v1/me") => ok(r#"{"csrf_token":"proof"}"#),
        ("POST", "/v1/servers/s-1/power") => status(204),
        ("GET", "/v1/servers/s-1/files/content?path=a%2F%C3%A9%3Fb%26c") => ok(vec![0, 255]),
        ("PUT", "/v1/servers/s-1/files/content?path=a") => status(204),
        ("GET", "/v1/servers/s-1/console") => ok(": connected\n\ndata: one\n\n"),
        ("GET", "/v1/live") => ok(": still here\n\n"),
        _ => Answer {
            status: 403,
            ..ok(r#"{"detail":"you may not do this"}"#)
        },
    })
    .await;
    let site = signed_in(url, true).await;
    let start = json!({"action": "start"});
    let started = site.ask(asked("POST", "servers/s-1/power", start)).await;
    assert_eq!(started.unwrap().status, 204);
    // As it is, not as text.
    let file = site.server_file("s-1", "path=a%2F%C3%A9%3Fb%26c").await.unwrap();
    assert_eq!(small(file, 9).await.unwrap(), [0, 255]);
    site.put_server_file("s-1", "path=a", b"new".to_vec())
        .await
        .unwrap();
    assert!(site.console("s-1").await.is_ok());
    // This one speaks no WebSocket.
    assert!(site.live().await.is_err());
    let refused = site.console("s-2").await.unwrap_err().to_string();
    assert_eq!(refused, "ModKitsu refused: you may not do this.");
    let before = heard.lock().unwrap().len();
    assert!(site.server_file("../me", "").await.is_err());
    let heard = heard.lock().unwrap();
    assert_eq!(heard.len(), before);
    let put = heard.iter().find(|r| r.method == "PUT").unwrap();
    assert_eq!(
        (put.header("x-csrf-token"), put.body.as_str()),
        (Some("proof"), "new")
    );
}

#[test]
fn a_console_comes_in_pieces() {
    let mut lines = Lines::default();
    assert!(lines.take(b": connected\n\ndata: caf\xc3").is_empty());
    assert_eq!(lines.take(b"\xa9\n\ndata: \n\nda"), ["caf\u{e9}", ""]);
    assert_eq!(lines.take(b"ta: data: x\n\n: alive\n\n"), ["data: x"]);
}

#[tokio::test]
async fn files_go_to_the_site_only() {
    let (url, heard) = serve(|_| ok("")).await;
    let site = signed_in(url.clone(), true).await;
    let port = url.rsplit(':').next().unwrap();
    for elsewhere in [
        "https://example.org/a",
        "file:///etc/passwd",
        "http://127.0.0.1.example.org/a",
        &format!("http://localhost:{port}/a"),
        "a",
    ] {
        assert!(site.send_file(elsewhere, b"x".to_vec()).await.is_err());
    }
    assert!(heard.lock().unwrap().is_empty());
    site.send_file(&format!("{url}/place?sign=1"), b"file".to_vec())
        .await
        .unwrap();
    let heard = heard.lock().unwrap();
    assert_eq!(
        (heard[0].method.as_str(), heard[0].body.as_str()),
        ("PUT", "file")
    );
    // Its address is what lets it in.
    assert_eq!(heard[0].header("cookie"), None);
}

#[tokio::test]
async fn without_a_session_nobody_is_signed_in() {
    // It ended on the site.
    let (url, _) = serve(|_| status(401)).await;
    let site = signed_in(url, true).await;
    let inbox = site.ask(asked("GET", "me/notifications", Value::Null)).await;
    assert_eq!(inbox.unwrap().status, 401);
    assert!(site.secrets.get(SESSION).is_none());
    // An older launcher kept only the token, which then ends too.
    let (url, asked) = serve(|_| status(204)).await;
    let site = signed_in(url, false).await;
    assert!(site.me().await.unwrap().is_none());
    assert!(site.secrets.get("modkitsu").is_none());
    assert_eq!(asked.lock().unwrap()[0].method, "DELETE");
}

/// A proxy may send it in pieces and not say how long it is, as the one before ModKitsu does.
#[tokio::test]
async fn a_picture_may_come_without_its_length() {
    let (url, _) = serve(|r| Answer {
        unmeasured: true,
        ..ok(vec![7; if r.path == "/small" { 1000 } else { 1001 }])
    })
    .await;
    let get = async |path: &str| small(reqwest::get(format!("{url}{path}")).await.unwrap(), 1000).await;
    assert_eq!(get("/small").await.unwrap(), [7; 1000]);
    assert!(get("/large").await.is_err());
}

#[tokio::test]
#[ignore]
async fn signs_in_keeps_a_skin_and_signs_out() {
    let site = ModKitsu {
        client: reqwest::Client::new(),
        site: env::var("SITE").unwrap(),
        secrets: Secrets::in_memory(),
    };
    let browse = |address: &str| {
        fs::write(env::var("ADDRESS").unwrap(), address).unwrap();
        Ok(())
    };
    let me = site.sign_in(browse).await.unwrap();
    assert_eq!(site.me().await.unwrap().unwrap().id, me.id);

    let png = fs::read(env::var("SKIN").unwrap()).unwrap();
    site.add_skin("From the launcher", true, "java", png)
        .await
        .unwrap();
    let skins = site.skins().await.unwrap();
    assert_eq!((skins.len(), skins[0].slim, skins[0].active), (1, true, false));
    site.wear(&skins[0].id).await.unwrap();
    assert!(site.skins().await.unwrap()[0].active);
    assert!(site.picture(&skins[0]).await.unwrap().starts_with(b"\x89PNG"));
    site.delete_skin(&skins[0].id).await.unwrap();
    assert!(site.skins().await.unwrap().is_empty());

    let refused = site
        .add_skin("Not a picture", false, "java", b"no".to_vec())
        .await;
    assert!(refused.unwrap_err().to_string().starts_with("ModKitsu refused: "));

    let tell = async |method: &str, path: String, body: Value| -> Value {
        let answer = site.ask(asked(method, &path, body)).await.unwrap();
        assert!(
            answer.status < 300,
            "{method} {path}: {} {}",
            answer.status,
            answer.body
        );
        serde_json::from_str(&answer.body).unwrap_or_default()
    };
    let person = tell("GET", format!("users/{}", me.username), Value::Null).await;
    assert_eq!(person["id"], me.id);
    let values = json!({"name": "From the launcher", "description": "", "visibility": "private"});
    let made = tell("POST", "collections".into(), values).await;
    let list = tell("GET", format!("collections?owner={}", me.id), Value::Null).await;
    assert_eq!(list["items"][0]["id"], made["id"]);
    let made = format!("collections/{}", made["id"].as_str().unwrap());
    tell("DELETE", made, Value::Null).await;
    let same = json!({"username": me.username, "display_name": "Launched"});
    assert_eq!(tell("PATCH", "me".into(), same).await["display_name"], "Launched");
    site.sign_out().await.unwrap();
    assert!(site.me().await.unwrap().is_none());
}

#[tokio::test]
async fn news_come_over_a_websocket() {
    let server = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", server.local_addr().unwrap());
    let site = signed_in(url, true).await;
    let serving = tokio::spawn(async move {
        let (mut stream, _) = server.accept().await.unwrap();
        // The cookie of the session goes along, so that the site knows whose news to tell.
        let mut head = [0; 2048];
        loop {
            let n = stream.peek(&mut head).await.unwrap();
            if head[..n].ends_with(b"\r\n\r\n") {
                assert!(String::from_utf8_lossy(&head[..n]).contains("__Host-session="));
                break;
            }
        }
        let mut page = tokio_tungstenite::accept_async(&mut stream).await.unwrap();
        let asked = page.next().await.unwrap().unwrap();
        assert_eq!(asked.to_text().unwrap(), r#"{"follow":["launcher"]}"#);
        page.send(Message::Ping(Vec::new().into())).await.unwrap();
        page.send(Message::text("news")).await.unwrap();
        page.close(Some(CloseFrame {
            code: 1012.into(),
            reason: "".into(),
        }))
        .await
        .unwrap();
    });
    let mut live = site.live().await.unwrap();
    live.ask(r#"{"follow":["launcher"]}"#.into()).await.unwrap();
    assert_eq!(live.next().await.unwrap(), Heard::News("news".into()));
    assert_eq!(live.next().await.unwrap(), Heard::End(1012));
    serving.await.unwrap();
}

#[tokio::test]
async fn several_accounts_take_turns_and_share_one_list_of_friends() {
    let (url, _) = serve(|r| {
        let of_a = r.header("cookie") == Some("__Host-session=secret");
        match r.path.as_str() {
            "/v1/me/friends" if of_a => ok(r#"{"items":[
                {"user_id":"x","state":"asked","online":false,"playing":"","code":""}]}"#),
            "/v1/me/friends" => ok(r#"{"items":[
                {"user_id":"x","state":"friend","online":true,"playing":"Caves","code":"c"},
                {"user_id":"y","state":"asks","online":false,"playing":"","code":""}]}"#),
            "/v1/users/x" => ok(r#"{"id":"x","username":"maple"}"#),
            "/v1/users/y" => ok(r#"{"id":"y","username":"rowan"}"#),
            _ => status(404),
        }
    })
    .await;
    let site = signed_in(url, true).await;
    site.secrets.set("modkitsu-me", r#"{"id":"a","username":"amy"}"#);
    site.secrets.set("modkitsu-others", "b");
    site.secrets.set(
        "modkitsu:b",
        r#"{"token":"other","session":"second","me":{"id":"b","username":"ben"}}"#,
    );

    let friends = site.friends().await.unwrap();
    let seen: Vec<_> = friends
        .iter()
        .map(|f| (f.name.as_str(), f.state.as_str(), f.via.as_str(), f.online))
        .collect();
    assert_eq!(
        seen,
        [("maple", "friend", "b", true), ("rowan", "asks", "b", false)]
    );

    let names = |site: &ModKitsu| {
        let all = site.accounts();
        all.iter()
            .map(|a| (a.me.username.clone(), a.active))
            .collect::<Vec<_>>()
    };
    assert_eq!(names(&site), [("amy".into(), true), ("ben".into(), false)]);
    site.switch("b").unwrap();
    assert_eq!(names(&site), [("ben".into(), true), ("amy".into(), false)]);
    assert_eq!(site.account().as_deref(), Some("b"));
    assert!(site.switch("nobody").is_err());

    // Who signs out makes room for the next.
    let _ = site.sign_out().await;
    assert_eq!(names(&site), [("amy".into(), true)]);
    assert_eq!(site.secrets.get("modkitsu-session").as_deref(), Some("secret"));
    assert_eq!(site.secrets.get("modkitsu:b"), None);
}
