use std::fs;

use modkitsu_core::{
    Error,
    settings::{Settings, Theme},
    versions,
};
use tokio::{
    io::{AsyncReadExt, AsyncWriteExt},
    net::TcpListener,
};

const LIST: &str = r#"{"latest":{"release":"26.4.1","snapshot":"26.5-snapshot-1"},"versions":[
    {"id":"26.5-snapshot-1","type":"snapshot","url":"x","time":"t","releaseTime":"2026-12-20T10:00:00+00:00"},
    {"id":"a1.0.4","type":"old_alpha","url":"x","time":"t","releaseTime":"2010-07-08T22:00:00+00:00"}]}"#;

/// Answers one request and is gone.
async fn once(status: &'static str, body: &'static str) -> String {
    let server = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}/", server.local_addr().unwrap());
    tokio::spawn(async move {
        let (mut stream, _) = server.accept().await.unwrap();
        let _ = stream.read(&mut [0; 4096]).await.unwrap();
        let head = format!(
            "HTTP/1.1 {status}\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
            body.len()
        );
        stream.write_all((head + body).as_bytes()).await.unwrap();
    });
    url
}

#[test]
fn settings_survive_a_restart_and_a_broken_file() {
    let dir = tempfile::tempdir().unwrap();
    let inside = dir.path().join("not there yet");
    assert_eq!(Settings::load(&inside).theme, Theme::System);

    let dark = Settings {
        theme: Theme::Dark,
        tray: false,
        hide_in_game: false,
        renew: false,
        discord: false,
        appear: true,
        notify: false,
    };
    dark.save(&inside).unwrap();
    dark.save(&inside).unwrap();
    assert_eq!(Settings::load(&inside), dark);
    // Those of launchers that did not renew themselves yet.
    std::fs::write(inside.join("settings.json"), r#"{"theme":"dark"}"#).unwrap();
    assert!(Settings::load(&inside).renew);
    // Staying in the tray is how it comes, also for whoever had the old switch off.
    std::fs::write(inside.join("settings.json"), r#"{"minimise":false}"#).unwrap();
    let kept = Settings::load(&inside);
    assert!(kept.tray && kept.hide_in_game);
    assert_eq!(
        fs::read_dir(&inside).unwrap().count(),
        1,
        "nothing is left behind"
    );

    fs::write(inside.join("settings.json"), r#"{"theme":"da"#).unwrap();
    assert_eq!(Settings::load(&inside), Settings::default());
    fs::write(inside.join("settings.json"), r#"{"from a newer launcher":1}"#).unwrap();
    assert_eq!(Settings::load(&inside), Settings::default());
}

#[tokio::test]
async fn versions_are_listed_and_kept_for_without_a_connection() {
    let dir = tempfile::tempdir().unwrap();
    let client = reqwest::Client::new();

    let got = versions::list(&client, &once("200 OK", LIST).await, dir.path())
        .await
        .unwrap();
    assert_eq!((got.latest.release.as_str(), got.offline), ("26.4.1", false));
    assert_eq!(
        (got.versions[1].id.as_str(), got.versions[1].kind.as_str()),
        ("a1.0.4", "old_alpha")
    );

    // No answer, an error and nonsense: each gives the list from last time and leaves it alone.
    for url in [
        "http://127.0.0.1:1/".to_owned(),
        once("503 Service Unavailable", "").await,
        once("200 OK", "<html>").await,
    ] {
        let got = versions::list(&client, &url, dir.path()).await.unwrap();
        assert_eq!((got.versions.len(), got.offline), (2, true), "{url}");
    }
}

#[tokio::test]
async fn without_a_connection_or_an_earlier_list_it_says_why() {
    let dir = tempfile::tempdir().unwrap();
    let got = versions::list(
        &reqwest::Client::new(),
        &once("404 Not Found", "").await,
        dir.path(),
    )
    .await;
    assert!(matches!(got, Err(Error::Http(_))), "{got:?}");
}

/// Mojang's own list. `cargo test -- --ignored`, as it needs the internet.
#[tokio::test]
#[ignore]
async fn the_real_list_can_be_read() {
    let dir = tempfile::tempdir().unwrap();
    let got = versions::list(&reqwest::Client::new(), versions::MANIFEST, dir.path())
        .await
        .unwrap();
    assert!(!got.offline && got.versions.len() > 900);
    for kind in ["release", "snapshot", "old_beta", "old_alpha"] {
        assert!(got.versions.iter().any(|v| v.kind == kind), "{kind}");
    }
}
