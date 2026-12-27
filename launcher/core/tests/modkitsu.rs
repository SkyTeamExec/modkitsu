//! A whole life on a running ModKitsu, whose address is written to a file for somebody to open and allow:
//! `SITE=http://localhost:8080 SKIN=skin.png ADDRESS=address.txt cargo test --test modkitsu -- --ignored`

use std::{env, fs};

use modkitsu_core::{modkitsu::ModKitsu, secrets::Secrets};

#[tokio::test]
#[ignore]
async fn signs_in_keeps_a_skin_and_signs_out() {
    let site = ModKitsu {
        client: reqwest::Client::new(),
        site: env::var("SITE").unwrap(),
        secrets: Secrets::in_memory(),
    };
    let asked = |address: &str| {
        fs::write(env::var("ADDRESS").unwrap(), address).unwrap();
        Ok(())
    };
    let (me, session) = site.sign_in(asked).await.unwrap();
    assert_eq!(site.me().await.unwrap().unwrap().id, me.id);

    let png = fs::read(env::var("SKIN").unwrap()).unwrap();
    site.add_skin("From the launcher", true, png).await.unwrap();
    let skins = site.skins().await.unwrap();
    assert_eq!((skins.len(), skins[0].slim, skins[0].active), (1, true, false));
    site.wear(&skins[0].id).await.unwrap();
    assert!(site.skins().await.unwrap()[0].active);
    assert!(site.picture(&skins[0]).await.unwrap().starts_with(b"\x89PNG"));
    site.delete_skin(&skins[0].id).await.unwrap();
    assert!(site.skins().await.unwrap().is_empty());

    let refused = site.add_skin("Not a picture", false, b"no".to_vec()).await;
    assert!(refused.unwrap_err().to_string().starts_with("ModKitsu refused: "));

    assert!(session.is_some());
    site.sign_out(session).await.unwrap();
    assert!(site.me().await.unwrap().is_none());
}
