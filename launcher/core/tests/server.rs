//! Playing on a server: the instance that is only for it, and the mods it has.

use std::sync::{
    Arc,
    atomic::{AtomicUsize, Ordering},
};

use modkitsu_core::{
    content::Kind,
    download::Progress,
    instance::{Instance, Instances},
    modkitsu::ModKitsu,
    secrets::Secrets,
    server::{Home, by_hand, strangers},
};
use serde_json::json;
use sha2::{Digest, Sha512};

mod common;
use common::{ok, serve, status};

fn site(url: String) -> ModKitsu {
    let secrets = Secrets::in_memory();
    secrets.set("modkitsu-session", "secret");
    ModKitsu {
        client: reqwest::Client::new(),
        site: url,
        secrets,
    }
}

/// The site and the machine of a server in one: a page, two mods, and the content of the unknown one.
#[tokio::test]
async fn an_instance_follows_the_mods_of_its_server() {
    let sum = |b: &[u8]| {
        Sha512::digest(b)
            .iter()
            .map(|b| format!("{b:02x}"))
            .collect::<String>()
    };
    let (known, own) = (b"a mod that a site knows".to_vec(), b"made by the owner".to_vec());
    let (known_sum, own_sum) = (sum(&known), sum(&own));
    let later = Arc::new(AtomicUsize::new(0));
    let (now, k, o) = (later.clone(), known_sum.clone(), own_sum.clone());
    let (url, _) = serve(move |request| {
        let base = format!("http://{}", request.header("host").unwrap());
        let m = |file: &str, body: &[u8], sum: &str, source: &str, url: String, side: &str| {
            json!({"file": file, "size": body.len(), "sha512": sum, "source": source, "project_id": file,
                "version_id": "1", "title": file, "icon": "", "slug": "", "version": "1", "client_side": side, "url": url})
        };
        match request.path.as_str() {
            "/v1/play/abc" => ok(json!({"id": "s", "code": "abc", "title": "Kebun", "icon": "", "address": "",
                "loader": "fabric", "game_version": "1.21.4", "online_mode": false, "relay": true,
                "running": true, "may_join": true}).to_string()),
            "/v1/play/abc/mods" => {
                let mut items = vec![
                    m("own.jar", &own, &o, "", String::new(), ""),
                    m("server-only.jar", &own, &o, "modrinth", String::new(), "unsupported"),
                ];
                if now.load(Ordering::SeqCst) == 0 {
                    items.push(m("known.jar", &known, &k, "modrinth", format!("{base}/known.jar"), "required"));
                }
                ok(json!({"items": items}).to_string())
            }
            "/known.jar" => ok(known.clone()),
            path if path == format!("/v1/play/abc/mods/{o}/content") => ok(own.clone()),
            _ => status(404),
        }
    })
    .await;
    let site = site(url);
    let dir = tempfile::tempdir().unwrap();
    let instances = Instances::new(dir.path());
    let page = site.server_page("abc").await.unwrap();
    let mods = site.server_mods(&page).await.unwrap();
    assert_eq!(mods.len(), 2, "what only the server needs stays there");
    let asked = strangers(&mods, None);
    assert_eq!(
        asked.iter().map(|m| m.file.as_str()).collect::<Vec<_>>(),
        ["own.jar"]
    );

    let made = instances
        .create(Instance {
            name: page.title.clone(),
            loader: page.loader(),
            server: Some(Home {
                id: page.id.clone(),
                ..Home::default()
            }),
            ..Instance::default()
        })
        .unwrap();
    let id = made.id;
    let mine = instances.game(&id).unwrap().join("mods/mine.jar");
    std::fs::create_dir_all(mine.parent().unwrap()).unwrap();
    std::fs::write(&mine, "the person's own").unwrap();
    let progress = Progress::default();
    let files = || {
        let look = instances.look(&id).unwrap().items.into_iter();
        let mut names: Vec<_> = look.map(|i| (i.file, i.on)).collect();
        names.sort();
        names
    };
    let on = |name: &str| (name.to_owned(), true);
    instances
        .follow(&site.client, &site, &page, &id, &mods, &progress)
        .await
        .unwrap();
    assert_eq!(files(), [on("known.jar"), on("mine.jar"), on("own.jar")]);
    assert_eq!(instances.of_server("s").unwrap().id, id);
    // Nothing is asked again, and nothing that the server needs stays off.
    assert!(strangers(&mods, Some(&instances.look(&id).unwrap())).is_empty());
    instances.switch(&id, Kind::Mod, "own.jar", false).unwrap();
    // The server lets go of one: it goes here too, and what is the person's own stays.
    later.store(1, Ordering::SeqCst);
    let mods = site.server_mods(&page).await.unwrap();
    instances
        .follow(&site.client, &site, &page, &id, &mods, &progress)
        .await
        .unwrap();
    assert_eq!(files(), [on("mine.jar"), on("own.jar")]);
    // One whose maker lets nobody else hand it out is asked for by name.
    let mut closed = mods.clone();
    (closed[0].source, closed[0].sha512) = ("curseforge".into(), "0".repeat(128));
    assert_eq!(by_hand(&closed, &instances.look(&id).unwrap()).len(), 1);
}
