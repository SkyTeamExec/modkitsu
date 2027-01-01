//! The way into a server that no port was opened for, with a relay on this computer.

use std::{
    process::Command,
    sync::{
        Arc, Mutex,
        atomic::{AtomicUsize, Ordering},
    },
    time::Duration,
};

use modkitsu_core::{modkitsu::ModKitsu, relay::Door, secrets::Secrets};
use serde_json::json;
use sha2::{Digest, Sha256};
use tokio::{
    io::{AsyncReadExt, AsyncWriteExt},
    net::{TcpListener, TcpStream},
};
use tokio_native_tls::{TlsAcceptor, native_tls};

mod common;
use common::{Answer, ok, serve, status};

/// What a relay shows, and its pin.
fn identity() -> (TlsAcceptor, String) {
    let dir = tempfile::tempdir().unwrap();
    // Made here, so that no key lies in the repository. The same kind as relay/main.go makes.
    let openssl = |words: &str| {
        let made = Command::new("openssl")
            .args(words.split(' '))
            .current_dir(&dir)
            .output()
            .expect("this test needs openssl");
        assert!(made.status.success(), "{}", String::from_utf8_lossy(&made.stderr));
    };
    openssl(
        "req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj /CN=modkitsu -keyout key.pem -out cert.pem",
    );
    // The one form of such a key that every system takes.
    openssl(
        "pkcs12 -export -inkey key.pem -in cert.pem -out id.p12 -passout pass:x -keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES -macalg sha1",
    );
    let read = |name| std::fs::read(dir.path().join(name)).unwrap();
    let certificate = native_tls::Certificate::from_pem(&read("cert.pem")).unwrap();
    let pin = Sha256::digest(certificate.to_der().unwrap());
    let pin = pin.iter().map(|b| format!("{b:02x}")).collect();
    let identity = native_tls::Identity::from_pkcs12(&read("id.p12"), "x").unwrap();
    (
        TlsAcceptor::from(native_tls::TlsAcceptor::new(identity).unwrap()),
        pin,
    )
}

/// A relay that hears a ticket and then repeats what it is told, until "bye". Returns its address and its pin.
async fn relay() -> (String, String) {
    let (acceptor, pin) = identity();
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = listener.local_addr().unwrap().to_string();
    tokio::spawn(async move {
        loop {
            let (stream, _) = listener.accept().await.unwrap();
            let acceptor = acceptor.clone();
            tokio::spawn(async move {
                let Ok(mut stream) = acceptor.accept(stream).await else {
                    return;
                };
                let mut buffer = [0; 1024];
                while let Ok(n @ 1..) = stream.read(&mut buffer).await {
                    stream.write_all(&buffer[..n]).await.unwrap();
                    if buffer[..n].ends_with(b"bye") {
                        break;
                    }
                }
                let _ = stream.shutdown().await;
            });
        }
    });
    (address, pin)
}

fn site(url: String) -> ModKitsu {
    let secrets = Secrets::in_memory();
    secrets.set("modkitsu-session", "secret");
    ModKitsu {
        client: reqwest::Client::new(),
        site: url,
        secrets,
    }
}

/// Gives tickets with numbers, for these relays.
async fn tickets(relays: Vec<(String, String)>) -> (ModKitsu, Arc<AtomicUsize>) {
    tickets_with(relays, 0).await
}

/// As above, for a server at this port.
async fn tickets_with(relays: Vec<(String, String)>, port: u16) -> (ModKitsu, Arc<AtomicUsize>) {
    let given = Arc::new(AtomicUsize::new(0));
    let count = given.clone();
    let (url, _) = serve(move |r| match (r.method.as_str(), r.path.as_str()) {
        ("GET", "/v1/me") => ok(r#"{"csrf_token":"proof"}"#),
        ("POST", "/v1/servers/s-1/relay-ticket") if r.header("x-csrf-token") == Some("proof") => {
            let n = count.fetch_add(1, Ordering::SeqCst);
            let relays: Vec<_> = relays
                .iter()
                .map(|(address, pin)| json!({"id": "r", "address": address, "pin": pin}))
                .collect();
            ok(json!({"ticket": format!("t{n}"), "relays": relays, "port": port}).to_string())
        }
        _ => status(404),
    })
    .await;
    (site(url), given)
}

async fn say(address: &str, words: &str) -> String {
    let mut game = TcpStream::connect(address).await.unwrap();
    game.write_all(words.as_bytes()).await.unwrap();
    // The game does not say that it is done, it just goes; so this waits for all it was told.
    let (mut heard, mut buffer) = (Vec::new(), [0; 1024]);
    while !heard.ends_with(words.as_bytes()) || words == "bye" {
        match game.read(&mut buffer).await {
            Ok(n @ 1..) => heard.extend_from_slice(&buffer[..n]),
            _ => break,
        }
    }
    String::from_utf8_lossy(&heard).into_owned()
}

/// Has the door open while `then` runs.
async fn during<T>(site: &ModKitsu, then: impl AsyncFnOnce(&str) -> T) -> T {
    let door = Door::open(site, "s-1").await.unwrap();
    let address = door.address().unwrap();
    assert!(address.starts_with("127.0.0.1:"), "{address}");
    let done = async {
        tokio::select! {
            never = door.keep(site) => match never {},
            done = then(&address) => done,
        }
    };
    tokio::time::timeout(Duration::from_secs(30), done).await.unwrap()
}

#[tokio::test]
async fn every_connection_brings_a_ticket_of_its_own() {
    // The first relay is gone.
    let (site, given) = tickets(vec![("127.0.0.1:1".into(), "00".into()), relay().await]).await;
    during(&site, async |address| {
        let (one, two) = tokio::join!(say(address, "hello"), say(address, "again"));
        let mut all = [one, two];
        all.sort();
        // One was for finding out whether anybody can join.
        let number = |s: &str| s.split_once('\n').unwrap().0.to_owned();
        assert_eq!([number(&all[0]), number(&all[1])], ["t1", "t2"]);
        assert!(all.iter().any(|a| a.ends_with("\nhello")) && all.iter().any(|a| a.ends_with("\nagain")));
        // Last words arrive, such as why somebody was thrown out.
        assert_eq!(say(address, "bye").await, "t3\nbye");
    })
    .await;
    assert_eq!(given.load(Ordering::SeqCst), 4);
}

#[tokio::test]
async fn voice_chat_goes_along_and_comes_back_after_a_break() {
    let (acceptor, pin) = identity();
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = listener.local_addr().unwrap().to_string();
    let lines = Arc::new(Mutex::new(Vec::new()));
    let kept = lines.clone();
    tokio::spawn(async move {
        loop {
            let (stream, _) = listener.accept().await.unwrap();
            let Ok(mut way) = acceptor.accept(stream).await else {
                continue;
            };
            let mut line = Vec::new();
            while !line.ends_with(b"\n") {
                line.push(way.read_u8().await.unwrap());
            }
            kept.lock().unwrap().push(String::from_utf8(line).unwrap());
            way.write_u8(0).await.unwrap();
            // Says two packets again, and is gone.
            for _ in 0..2 {
                let mut packet = vec![0; usize::from(way.read_u16().await.unwrap())];
                way.read_exact(&mut packet).await.unwrap();
                way.write_u16(packet.len() as u16).await.unwrap();
                way.write_all(&packet).await.unwrap();
            }
            let _ = way.shutdown().await;
            // Read to the end: Linux resets a way that closes with something unread, and what
            // was said back is then thrown away.
            tokio::spawn(async move {
                let _ = way.read_to_end(&mut Vec::new()).await;
            });
        }
    });
    // Free a moment ago.
    let free = tokio::net::UdpSocket::bind("127.0.0.1:0").await.unwrap();
    let port = free.local_addr().unwrap().port();
    drop(free);
    let (site, _) = tickets_with(vec![(address, pin)], port).await;
    let door = Door::open(&site, "s-1").await.unwrap();
    let speak = async {
        let game = tokio::net::UdpSocket::bind("127.0.0.1:0").await.unwrap();
        let mut heard = Vec::new();
        while heard.len() < 4 {
            // As the mods do: again until there is an answer.
            let words = format!("packet {}", heard.len());
            game.send_to(words.as_bytes(), ("127.0.0.1", port)).await.unwrap();
            let mut buffer = [0; 100];
            let answer = tokio::time::timeout(Duration::from_millis(700), game.recv_from(&mut buffer)).await;
            if let Ok(Ok((n, _))) = answer {
                heard.push(String::from_utf8_lossy(&buffer[..n]).into_owned());
            }
        }
        heard
    };
    let heard = tokio::select! {
        never = door.keep(&site) => match never {},
        heard = tokio::time::timeout(Duration::from_secs(30), speak) => heard.unwrap(),
    };
    assert!(heard.iter().all(|h| h.starts_with("packet ")), "{heard:?}");
    let lines = lines.lock().unwrap();
    assert!(
        lines.len() >= 2 && lines.iter().all(|l| l.ends_with(" voice\n")),
        "{lines:?}"
    );
    assert_ne!(lines[0], lines[1]);
}

/// What a node remembers of a player: see platform/tunnel/session.go, which it is a small version of.
#[derive(Default)]
struct Node {
    heard: Vec<u8>,
    /// Of what was heard, how much the launcher has back.
    returned: usize,
    ways: Vec<String>,
}

/// A relay with a node behind it that says everything again, and breaks each way after `most` bytes.
async fn breaking(most: usize) -> (String, String, Arc<Mutex<Node>>) {
    let (acceptor, pin) = identity();
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = listener.local_addr().unwrap().to_string();
    let node = Arc::new(Mutex::new(Node::default()));
    let kept = node.clone();
    tokio::spawn(async move {
        loop {
            let (stream, _) = listener.accept().await.unwrap();
            let (acceptor, node) = (acceptor.clone(), kept.clone());
            tokio::spawn(async move {
                let mut way = acceptor.accept(stream).await.ok()?;
                let mut line = Vec::new();
                while !line.ends_with(b"\n") {
                    line.push(way.read_u8().await.ok()?);
                }
                way.write_u8(0).await.ok()?;
                let received = way.read_u64().await.ok()? as usize;
                let _oldest = way.read_u64().await.ok()?;
                let have = {
                    let mut node = node.lock().unwrap();
                    node.ways.push(String::from_utf8(line).unwrap().trim().to_owned());
                    assert!(received >= node.returned && received <= node.heard.len());
                    node.returned = received;
                    node.heard.len()
                };
                way.write_u8(0).await.ok()?;
                way.write_u64(have as u64).await.ok()?;
                let (mut at, mut passed) = (received, 0);
                loop {
                    let again = node.lock().unwrap().heard[at..].to_vec();
                    // No frame of a node is larger, and the launcher takes none that is.
                    for data in again.chunks(32 << 10) {
                        way.write_u8(0).await.ok()?;
                        way.write_u32(data.len() as u32).await.ok()?;
                        way.write_all(data).await.ok()?;
                        at += data.len();
                    }
                    let kind = way.read_u8().await.ok()?;
                    let mut data = vec![0; way.read_u32().await.ok()? as usize];
                    way.read_exact(&mut data).await.ok()?;
                    passed += data.len();
                    if passed > most {
                        return None::<()>; // without having taken this one
                    }
                    match kind {
                        0 => {
                            node.lock().unwrap().heard.extend(data);
                            let have = node.lock().unwrap().heard.len() as u64;
                            way.write_u8(1).await.ok()?;
                            way.write_u32(8).await.ok()?;
                            way.write_u64(have).await.ok()?;
                        }
                        1 => {
                            node.lock().unwrap().returned =
                                u64::from_be_bytes(data.try_into().unwrap()) as usize
                        }
                        _ => return None,
                    }
                }
            });
        }
    });
    (address, pin, node)
}

#[tokio::test]
async fn a_player_stays_in_when_the_way_breaks() {
    let (address, pin, node) = breaking(100_000).await;
    let (site, _) = tickets(vec![(address, pin)]).await;
    // The first packet of a client that joins, and then what it plays.
    let mut said = [&[16, 0, 0x80, 6, 9][..], b"localhost", &[0x63, 0xdd, 2]].concat();
    said.extend((0..300_000_u32).map(|i| (i * 7 / 3) as u8));
    let heard = during(&site, async |address| {
        let game = TcpStream::connect(address).await.unwrap();
        let (mut read, mut write) = game.into_split();
        let mut heard = vec![0; said.len()];
        let (wrote, got) = tokio::join!(write.write_all(&said), read.read_exact(&mut heard));
        wrote.unwrap();
        got.unwrap();
        heard
    })
    .await;
    assert!(heard == said, "not what was said");
    let node = node.lock().unwrap();
    assert!(node.ways.len() >= 3, "{:?}", node.ways);
    // Each way with a ticket of its own, and all with the same session.
    let mut parts: Vec<_> = node.ways.iter().map(|w| w.split_once(' ').unwrap()).collect();
    assert!(parts.iter().all(|p| p.1 == parts[0].1 && p.1.len() == 32));
    parts.dedup();
    assert_eq!(parts.len(), node.ways.len());
}

#[tokio::test]
async fn a_relay_that_modkitsu_did_not_name_hears_nothing() {
    let (address, _) = relay().await;
    let (site, _) = tickets(vec![(address, "00".repeat(32))]).await;
    let heard = during(&site, async |address| say(address, "hello").await).await;
    assert!(heard.contains("not the one that ModKitsu named"), "{heard}");
    assert!(!heard.contains("hello"));
}

#[tokio::test]
async fn whoever_may_not_join_is_told_before_the_game_starts() {
    let (url, _) = serve(|r| match r.method.as_str() {
        "GET" => ok(r#"{"csrf_token":"proof"}"#),
        _ => Answer {
            status: 409,
            ..ok(r#"{"code":"not_connected","detail":"the server is not connected to a relay right now"}"#)
        },
    })
    .await;
    let Err(cause) = Door::open(&site(url), "s-1").await else {
        panic!("it opened");
    };
    assert_eq!(
        cause.to_string(),
        "ModKitsu refused: the server is not connected to a relay right now."
    );
    // Its id cannot lead anywhere else.
    let (url, heard) = serve(|_| ok("{}")).await;
    for id in ["", "../me", "a/b", "a?b"] {
        assert!(Door::open(&site(url.clone()), id).await.is_err());
    }
    assert!(heard.lock().unwrap().is_empty());
}

#[tokio::test]
async fn a_world_takes_its_guests_and_is_reached_by_its_code() {
    let (acceptor, pin) = identity();
    let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = listener.local_addr().unwrap().to_string();
    let (heard, mut said) = tokio::sync::mpsc::unbounded_channel::<String>();
    tokio::spawn(async move {
        loop {
            let (stream, _) = listener.accept().await.unwrap();
            let (acceptor, heard) = (acceptor.clone(), heard.clone());
            tokio::spawn(async move {
                let mut way = acceptor.accept(stream).await.unwrap();
                let mut line = Vec::new();
                while !line.ends_with(b"\n") {
                    line.push(way.read_u8().await.unwrap());
                }
                let line = String::from_utf8(line).unwrap();
                heard.send(line.trim().to_owned()).unwrap();
                if line == "open host\n" {
                    way.write_all(b"\0guest abc\n").await.unwrap();
                    let _ = way.read_u8().await; // the line stays
                } else if line == "abc for\n" {
                    way.write_all(b"knock").await.unwrap();
                    let mut back = [0; 5];
                    way.read_exact(&mut back).await.unwrap();
                    heard.send(String::from_utf8_lossy(&back).into_owned()).unwrap();
                }
            });
        }
    });
    let relays = json!([{"id": "r", "address": address, "pin": pin, "onward_ms": 0}]);
    let (url, _) = serve(move |r| match (r.method.as_str(), r.path.as_str()) {
        ("GET", "/v1/me") => ok(r#"{"csrf_token":"proof"}"#),
        ("POST", "/v1/worlds") => {
            ok(json!({"code": "ABCD2345", "ticket": "open", "relays": relays}).to_string())
        }
        ("POST", "/v1/worlds/ABCD2345/join") => ok(json!({"ticket": "come", "relays": relays}).to_string()),
        _ => status(404),
    })
    .await;
    let site = site(url);

    // The game that was opened to the network repeats what it hears.
    let game = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let port = game.local_addr().unwrap().port();
    tokio::spawn(async move {
        let (mut c, _) = game.accept().await.unwrap();
        let mut buffer = [0; 64];
        while let Ok(n @ 1..) = c.read(&mut buffer).await {
            c.write_all(&buffer[..n]).await.unwrap();
        }
    });
    let hosting = modkitsu_core::relay::host(&site, port).await.unwrap();
    assert_eq!(hosting.code, "ABCD2345");
    let hosting = tokio::spawn(hosting.keep());
    let mut next = async || {
        tokio::time::timeout(Duration::from_secs(10), said.recv())
            .await
            .unwrap()
            .unwrap()
    };
    assert_eq!(next().await, "open host");
    assert_eq!(next().await, "abc for");
    assert_eq!(next().await, "knock");
    hosting.abort();

    assert!(Door::open(&site, "world:NOBODY23").await.is_err());
    let door = Door::open(&site, "world:ABCD2345").await.unwrap();
    let at = door.address().unwrap();
    tokio::select! {
        never = door.keep(&site) => match never {},
        () = async {
            let mut game = TcpStream::connect(&at).await.unwrap();
            game.write_all(b"hi").await.unwrap();
            assert_eq!(next().await, "come");
        } => (),
    }
}

#[test]
fn the_log_says_where_the_world_was_opened() {
    use modkitsu_core::relay::lan_port;
    assert_eq!(
        lan_port("[Server thread/INFO]: Started serving on 51234"),
        Some(51234)
    );
    let log = "Started serving on 1000\n[CHAT] Local game hosted on port [2000]\nbye";
    assert_eq!(lan_port(log), Some(2000));
    assert_eq!(lan_port("[Server thread/INFO]: Preparing level"), None);
}
