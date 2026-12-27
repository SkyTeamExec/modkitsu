mod common;

use std::{
    fs,
    sync::atomic::{AtomicU32, Ordering::Relaxed},
};

use common::{Answer, ok, serve, status};
use modkitsu_core::download::{File, Progress, Sum, fetch};
use sha1::{Digest, Sha1};

fn sum(bytes: &[u8]) -> Option<Sum> {
    Some(Sum::Sha1(
        Sha1::digest(bytes).iter().map(|b| format!("{b:02x}")).collect(),
    ))
}

#[tokio::test]
async fn a_broken_connection_goes_on_where_it_ended() {
    let body: Vec<u8> = (0..200_000u32).map(|n| (n % 251) as u8).collect();
    let (whole, tries) = (body.clone(), AtomicU32::new(0));
    let (url, asked) = serve(move |r| match r.header("range") {
        None if tries.fetch_add(1, Relaxed) == 0 => Answer {
            cut: Some(120_000),
            ..ok(whole.clone())
        },
        None => status(500),
        Some(range) => {
            let from: usize = range
                .strip_prefix("bytes=")
                .unwrap()
                .strip_suffix('-')
                .unwrap()
                .parse()
                .unwrap();
            Answer {
                status: 206,
                ..ok(&whole[from..])
            }
        }
    })
    .await;
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("a/b.bin");
    let file = File {
        url,
        path: path.clone(),
        sum: sum(&body),
        size: Some(200_000),
        executable: false,
    };
    let progress = Progress::default();
    fetch(
        &reqwest::Client::new(),
        vec![file.clone(), file.clone()],
        &progress,
    )
    .await
    .unwrap();
    assert_eq!(fs::read(&path).unwrap(), body);
    assert_eq!(asked.lock().unwrap().len(), 2, "one that broke, one for the rest");
    assert_eq!(
        (progress.done.load(Relaxed), progress.total.load(Relaxed)),
        (200_000, 200_000)
    );
    assert_eq!(
        fs::read_dir(path.parent().unwrap()).unwrap().count(),
        1,
        "nothing is left behind"
    );

    // It is there, so nobody is asked again.
    fetch(&reqwest::Client::new(), vec![file], &Progress::default())
        .await
        .unwrap();
    assert_eq!(asked.lock().unwrap().len(), 2);
}

#[tokio::test]
async fn a_wrong_file_never_gets_the_name() {
    let (url, asked) = serve(|_| ok("something else")).await;
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("mod.jar");
    let file = File {
        url,
        path: path.clone(),
        sum: sum(b"the mod"),
        ..File::default()
    };
    let problem = fetch(&reqwest::Client::new(), vec![file], &Progress::default())
        .await
        .unwrap_err();
    assert!(problem.to_string().contains("mod.jar"), "{problem}");
    assert_eq!(fs::read_dir(dir.path()).unwrap().count(), 0);
    assert_eq!(asked.lock().unwrap().len(), 4);
}

#[tokio::test]
async fn a_missing_file_is_not_asked_for_again() {
    let (url, asked) = serve(|_| status(404)).await;
    let dir = tempfile::tempdir().unwrap();
    let file = File {
        url,
        path: dir.path().join("x"),
        ..File::default()
    };
    assert!(
        fetch(&reqwest::Client::new(), vec![file], &Progress::default())
            .await
            .is_err()
    );
    assert_eq!(asked.lock().unwrap().len(), 1);
}
