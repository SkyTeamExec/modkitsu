//! Joining a server that no port was opened for. The game connects to a door on this computer, and from
//! there it goes on through a relay of ModKitsu. Each connection needs a ticket, which is good for a minute
//! and for one time, so the door asks for one whenever the game comes.
//!
//! Voice chat mods send packets of their own, to the address of the game and the port that the server has on
//! its machine. The door waits for them there and carries them beside the game.

use std::{
    collections::VecDeque,
    convert::Infallible,
    future::pending,
    net::SocketAddr,
    sync::{Mutex, MutexGuard, PoisonError},
    time::Duration,
};

use futures_util::stream::{FuturesUnordered, StreamExt};
use serde::Deserialize;
use sha2::{Digest, Sha256};
use tokio::{
    io::{AsyncRead, AsyncReadExt, AsyncWrite, AsyncWriteExt, copy_bidirectional, split},
    net::{
        TcpListener, TcpStream, UdpSocket,
        tcp::{OwnedReadHalf, OwnedWriteHalf},
    },
    sync::Notify,
    time::{Instant, interval, sleep, timeout, timeout_at},
};
use tokio_native_tls::{TlsConnector, TlsStream, native_tls};

use crate::{Error, Result, modkitsu::ModKitsu, said, server::port_of};

/// What ModKitsu says to somebody who may join.
#[derive(Deserialize)]
pub struct Ticket {
    ticket: String,
    /// Under which friends find a world that is being opened.
    #[serde(default)]
    code: String,
    /// The least busy first.
    relays: Vec<Relay>,
    /// Where voice chat mods send to.
    #[serde(default)]
    port: u16,
}
#[derive(Clone, Deserialize)]
struct Relay {
    address: String,
    /// The SHA-256 of its certificate, in hexadecimal.
    pin: String,
    /// How long it takes from there to the server and back.
    #[serde(default)]
    onward_ms: f64,
}

type Way = TlsStream<TcpStream>;

/// What a door leads to, where it is not a server: a world that somebody opened to their network.
pub const WORLD: &str = "world:";

/// The port at which the game opened a world to the network, as its log says it; the last one counts.
pub fn lan_port(log: &str) -> Option<u16> {
    log.lines().rev().find_map(|line| {
        let rest = (line.split_once("Local game hosted on port ").map(|(_, r)| r))
            .or_else(|| line.split_once("Started serving on ").map(|(_, r)| r))?;
        let digits: String = rest
            .chars()
            .skip_while(|c| *c == '[')
            .take_while(char::is_ascii_digit)
            .collect();
        digits.parse().ok()
    })
}

/// A world of this computer that friends can come into.
pub struct Hosting {
    pub code: String,
    line: Way,
    relay: Relay,
    port: u16,
}

/// Opens the game that listens at `port` on this computer to whoever has the code.
pub async fn host(site: &ModKitsu, port: u16) -> Result<Hosting> {
    let ticket = site.open_world().await?;
    let (address, mut line) = nearest(&ticket.relays, &[]).await?;
    let opened = timeout(TRUST, enter(&mut line, &ticket.ticket, "host")).await;
    opened
        .map_err(|_| Error::Said("The relay does not answer.".into()))?
        .map_err(|(_, why)| Error::Said(why))?;
    let relay = ticket.relays.into_iter().find(|r| r.address == address);
    Ok(Hosting {
        code: ticket.code,
        line,
        relay: relay.ok_or_else(|| Error::Said("No relay can be reached.".into()))?,
        port,
    })
}

impl Hosting {
    /// Lets guests in until the line to the relay ends, or this is dropped.
    pub async fn keep(mut self) {
        let mut guests = FuturesUnordered::new();
        // Kept over the turns of the loop: a line may arrive in pieces.
        let mut asked = Vec::new();
        loop {
            tokio::select! {
                byte = self.line.read_u8() => match byte {
                    Ok(b'\n') => {
                        if let Some(id) = String::from_utf8_lossy(&asked).strip_prefix("guest ") {
                            guests.push(guest(&self.relay, id.to_owned(), self.port));
                        }
                        asked.clear();
                    }
                    Ok(byte) if asked.len() < 100 => asked.push(byte),
                    _ => return,
                },
                Some(()) = guests.next() => (),
            }
        }
    }
}

/// Carries one connection of a guest to the game.
async fn guest(relay: &Relay, id: String, port: u16) {
    let way = async {
        let (_, mut way) = reach(relay).await?;
        way.write_all(format!("{id} for\n").as_bytes()).await?;
        let mut game = TcpStream::connect(("127.0.0.1", port)).await?;
        let _ = game.set_nodelay(true);
        copy_bidirectional(&mut way, &mut game).await?;
        Ok::<_, Error>(())
    };
    let _ = way.await;
}

pub struct Door {
    listener: TcpListener,
    /// None if something else has the port, such as the server itself on this computer: voice chat finds it
    /// without us.
    voice: Option<UdpSocket>,
    server: String,
}

impl Door {
    /// Fails where nobody could join now, so that the game does not start in vain.
    pub async fn open(site: &ModKitsu, server: &str) -> Result<Self> {
        let port = site.ticket(server).await?.port;
        Ok(Self {
            voice: match port {
                0 => None,
                port => UdpSocket::bind(("127.0.0.1", port)).await.ok(),
            },
            listener: match TcpListener::bind(("127.0.0.1", port_of(server))).await {
                Ok(listener) => listener,
                // Something else is there, or somebody plays here twice.
                Err(_) => TcpListener::bind("127.0.0.1:0").await?,
            },
            server: server.to_owned(),
        })
    }

    /// Where the game finds the server.
    pub fn address(&self) -> Result<String> {
        Ok(self.listener.local_addr()?.to_string())
    }

    /// Lets the game through until this is dropped, and with it every connection.
    pub async fn keep(&self, site: &ModKitsu) -> Infallible {
        let mut inside = FuturesUnordered::new();
        let mut voice = std::pin::pin!(self.speak(site));
        loop {
            tokio::select! {
                () = &mut voice => (), // it never ends
                came = self.listener.accept() => match came {
                    Ok((game, _)) => inside.push(self.carry(site, game)),
                    Err(_) => sleep(Duration::from_millis(200)).await,
                },
                Some(()) = inside.next() => (),
            }
        }
    }

    /// Carries what a voice chat mod sends, and what it is told, for as long as somebody talks.
    async fn speak(&self, site: &ModKitsu) {
        let Some(voice) = &self.voice else {
            return pending().await;
        };
        let mut packet = vec![0; 1 << 16];
        loop {
            // Fails on Windows when the game has gone, which matters to nobody.
            if let Ok((n, from)) = voice.recv_from(&mut packet[2..]).await {
                let way = async {
                    let ticket = site.ticket(&self.server).await?;
                    let (_, mut way) = nearest(&ticket.relays, &[]).await?;
                    enter(&mut way, &ticket.ticket, "voice")
                        .await
                        .map_err(|(_, why)| Error::Said(why))?;
                    Ok::<_, Error>(way)
                };
                if let Ok(Ok(way)) = timeout(TRUST, way).await {
                    talk(voice, way, &mut packet, n, from).await;
                }
            }
            // The mod asks again and again; ModKitsu and the relays need not.
            sleep(Duration::from_secs(2)).await;
        }
    }

    async fn carry(&self, site: &ModKitsu, mut game: TcpStream) {
        let _ = game.set_nodelay(true);
        // A world has no node to keep a player's place while another way is found.
        if !self.server.starts_with(WORLD) && joins(&game).await {
            return self.play(site, game).await;
        }
        let way = async {
            let ticket = site.ticket(&self.server).await?;
            let (_, mut way) = nearest(&ticket.relays, &[]).await?;
            way.write_all(format!("{}\n", ticket.ticket).as_bytes()).await?;
            Ok::<_, Error>(way)
        };
        match way.await {
            // However it ends, the game says so itself.
            Ok(mut relay) => drop(copy_bidirectional(&mut game, &mut relay).await),
            Err(why) => {
                let (mut read, mut write) = game.into_split();
                part(&mut read, &mut write, &why.to_string()).await;
            }
        }
    }

    /// Carries a player, over one relay after another if need be.
    async fn play(&self, site: &ModKitsu, game: TcpStream) {
        let mut id = [0; 16];
        if getrandom::fill(&mut id).is_err() {
            return;
        }
        let id: String = id.iter().map(|b| format!("{b:02x}")).collect();
        let (mut read, mut write) = game.into_split();
        let session = Session::default();
        let refused = tokio::select! {
            () = session.listen(&mut read) => None,
            refused = self.roam(site, &id, &session, &mut write) => refused,
        };
        if let Some(why) = refused {
            part(&mut read, &mut write, &why).await;
        }
    }

    /// Returns why the player never came in; nothing if they did.
    async fn roam(
        &self,
        site: &ModKitsu,
        id: &str,
        session: &Session,
        game: &mut OwnedWriteHalf,
    ) -> Option<String> {
        let mut inside = false;
        let mut lost = Instant::now();
        // Relays that led nowhere since the last good way.
        let mut avoid = Vec::new();
        loop {
            let entered = async {
                let ticket = site
                    .ticket(&self.server)
                    .await
                    .map_err(|e| (inside, e.to_string()))?;
                let near = nearest(&ticket.relays, &avoid).await;
                let (relay, mut way) = near.map_err(|e| (inside, e.to_string()))?;
                let answer = timeout(TRUST, enter(&mut way, &ticket.ticket, id)).await;
                let answer = answer.unwrap_or_else(|_| Err((true, "The relay does not answer.".into())));
                if answer.is_err() {
                    avoid.push(relay.clone());
                }
                answer.map(|()| (relay, way))
            };
            match entered.await {
                Ok((relay, way)) => {
                    inside = true;
                    let began = Instant::now();
                    if session.run(way, game).await == Ended::Over {
                        return None;
                    }
                    lost = Instant::now();
                    if began.elapsed() < TRUST {
                        avoid.push(relay);
                    } else {
                        avoid.clear();
                    }
                }
                // Tried again while the node still keeps the place, or before anybody waits long.
                Err((true, _)) if inside && lost.elapsed() < AWAY => sleep(Duration::from_secs(1)).await,
                Err((true, _)) if !inside && lost.elapsed() < TRUST && avoid.len() < 3 => {
                    sleep(Duration::from_millis(200)).await;
                }
                Err((_, why)) => return (!inside).then_some(why),
            }
        }
    }
}

/// Goes on until the way breaks. Each packet has its length in front: platform/tunnel/voice.go is the other
/// end. The first one is in `packet`, from its third byte on.
async fn talk(voice: &UdpSocket, way: Way, packet: &mut [u8], mut n: usize, from: SocketAddr) {
    let (mut read, mut write) = split(way);
    // A mod that connects anew comes from another port.
    let player = Mutex::new(from);
    let player = || player.lock().unwrap_or_else(PoisonError::into_inner);
    let up = async {
        loop {
            packet[..2].copy_from_slice(&(n as u16).to_be_bytes());
            write.write_all(&packet[..2 + n]).await?;
            write.flush().await?;
            let from;
            (n, from) = loop {
                if let Ok(next) = voice.recv_from(&mut packet[2..]).await {
                    break next;
                }
            };
            *player() = from;
        }
    };
    let down = async {
        let mut heard = vec![0; 1 << 16];
        loop {
            let n = usize::from(read.read_u16().await?);
            read.read_exact(&mut heard[..n]).await?;
            let to = *player();
            let _ = voice.send_to(&heard[..n], to).await;
        }
    };
    let _: std::io::Result<Infallible> = tokio::select! {
        ended = up => ended,
        ended = down => ended,
    };
}

/// Tells the game why it does not come in.
async fn part(read: &mut OwnedReadHalf, write: &mut OwnedWriteHalf, why: &str) {
    let _ = write.write_all(&farewell(why)).await;
    let _ = write.shutdown().await;
    // What the game still says is read, or the system would throw our words away.
    let mut rest = [0; 1024];
    let end = async { while matches!(read.read(&mut rest).await, Ok(1..)) {} };
    let _ = timeout(Duration::from_secs(2), end).await;
}

/// Whether the game wants to play, rather than to look at the server. Its first packet says so, which stays
/// unread.
async fn joins(game: &TcpStream) -> bool {
    let mut seen = [0; 2100]; // mod loaders write into the address
    let look = async {
        loop {
            let Ok(n @ 1..) = game.peek(&mut seen).await else {
                return false;
            };
            // How long it is, in one or two bytes, then 0 for a handshake, and what comes next at its end.
            let (size, start) = match seen[..n] {
                [a, ..] if a < 128 => (usize::from(a), 1),
                [a, b, ..] if b < 128 => (usize::from(a & 127) | usize::from(b) << 7, 2),
                [_] => (0, n),
                _ => return false,
            };
            if n > start && (seen[start] != 0 || size < 5 || start + size > seen.len()) {
                return false;
            }
            if n > start && n >= start + size {
                return matches!(seen[start + size - 1], 2 | 3);
            }
            sleep(Duration::from_millis(5)).await;
        }
    };
    timeout(Duration::from_secs(10), look).await.unwrap_or(false)
}

/// The relay over which the server is nearest: how far the relay is, and how far the server is from there.
async fn nearest(relays: &[Relay], avoid: &[String]) -> Result<(String, Way)> {
    let began = Instant::now();
    let mut tried: FuturesUnordered<_> = (relays.iter().enumerate())
        .map(|(i, relay)| async move {
            let way = timeout(Duration::from_secs(8), reach(relay)).await;
            let way = way.unwrap_or_else(|_| said("The relay does not answer."));
            way.map(|(took, way)| {
                let bad = if avoid.contains(&relay.address) { 1e6 } else { 0.0 };
                (took.as_secs_f64() * 1e3 + relay.onward_ms.max(0.0) + bad, i, way)
            })
        })
        .collect();
    let mut last = Error::Said("No relay can be reached.".into());
    let mut found: Vec<(f64, usize, Way)> = Vec::new();
    let mut until = began + Duration::from_secs(9);
    while let Ok(Some(one)) = timeout_at(until, tried.next()).await {
        match one {
            Ok(one) => {
                // To shake hands takes about three times to there and back. Whoever is not done by then is
                // farther away than this one.
                let wait = Duration::from_secs_f64((one.0 * 3.0 + 50.0).min(1500.0) / 1e3);
                until = until.min(began + wait);
                found.push(one);
            }
            Err(cause) => last = cause,
        }
    }
    let best = found.iter().map(|f| f.0).fold(f64::INFINITY, f64::min);
    // Among those that are about as near, the least busy.
    let chosen = found
        .into_iter()
        .filter(|f| f.0 <= best + 15.0)
        .min_by_key(|f| f.1);
    chosen
        .map(|(_, i, way)| (relays[i].address.clone(), way))
        .ok_or(last)
}

/// Shows a relay the ticket. Fails with whether another relay may do better, and why.
async fn enter(way: &mut Way, ticket: &str, session: &str) -> std::result::Result<(), (bool, String)> {
    let gone = |e: std::io::Error| (true, e.to_string());
    way.write_all(format!("{ticket} {session}\n").as_bytes())
        .await
        .map_err(gone)?;
    match way.read_u8().await.map_err(gone)? {
        0 => Ok(()),
        code => {
            let mut why = Vec::new();
            let _ = way.take(2000).read_to_end(&mut why).await;
            Err((code != 1, String::from_utf8_lossy(&why).into_owned()))
        }
    }
}

const LARGEST: usize = 32 << 10;
/// Bytes that are kept for sending them again.
const KEPT: usize = 1 << 20;
const ACK_AFTER: u64 = 256 << 10;
/// A way that is silent this long is broken.
const DEAF: Duration = Duration::from_secs(5);
/// How long one direction goes on when the other has ended; also how long a relay has to say anything, and
/// how long a way has to last to be a good one.
const TRUST: Duration = Duration::from_secs(10);
/// How long the node keeps the place of somebody whose way broke.
const AWAY: Duration = Duration::from_secs(30);

const DATA: u8 = 0;
const ACK: u8 = 1;
const END: u8 = 2;

/// A connection of the game that outlives the way it takes. platform/tunnel/session.go is the other end and
/// says how both talk.
#[derive(Default)]
struct Session {
    state: Mutex<State>,
    /// There is something to say.
    news: Notify,
    /// There is room to keep more.
    room: Notify,
}

#[derive(Default)]
struct State {
    /// What the game said and the node is not known to have.
    out: VecDeque<u8>,
    /// Where `out` begins.
    base: u64,
    out_ended: bool,
    /// The end arrived as well.
    out_done: bool,
    received: u64,
    in_ended: bool,
}

impl State {
    fn done(&self) -> bool {
        self.out_done && self.in_ended
    }

    /// Where everything that was said ends; the end counts as a byte.
    fn said(&self) -> u64 {
        self.base + self.out.len() as u64 + u64::from(self.out_ended && !self.out_done)
    }

    /// Lets go of what the node has. False if that cannot be.
    fn arrived(&mut self, have: u64) -> bool {
        if have > self.said() {
            return false;
        }
        let new = have.saturating_sub(self.base) as usize;
        if new > self.out.len() {
            self.out_done = true;
        }
        self.out.drain(..new.min(self.out.len()));
        self.base = self.base.max(have);
        true
    }
}

#[derive(PartialEq)]
enum Ended {
    /// The way broke.
    Lost,
    /// Everything is said, or the node does not know the session any more.
    Over,
}

impl Session {
    fn state(&self) -> MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }

    /// Takes what the game says. Returns a while after it has ended.
    async fn listen(&self, game: &mut OwnedReadHalf) {
        let mut buffer = vec![0; LARGEST];
        loop {
            while self.state().out.len() >= KEPT {
                self.room.notified().await;
            }
            let n = game.read(&mut buffer).await.unwrap_or(0);
            {
                let mut state = self.state();
                state.out.extend(&buffer[..n]);
                state.out_ended = n == 0;
            }
            self.news.notify_one();
            if n == 0 {
                return sleep(TRUST).await;
            }
        }
    }

    /// Goes on over a way until it breaks or all is said.
    async fn run(&self, mut way: Way, game: &mut OwnedWriteHalf) -> Ended {
        let greeting = async {
            let (received, base) = {
                let state = self.state();
                (state.received, state.base)
            };
            way.write_all(&[received.to_be_bytes(), base.to_be_bytes()].concat())
                .await?;
            Ok::<_, std::io::Error>((way.read_u8().await?, way.read_u64().await?))
        };
        let have = match timeout(DEAF, greeting).await {
            Ok(Ok((0, have))) => have,
            Ok(Ok(_)) => return Ended::Over,
            _ => return Ended::Lost,
        };
        if have < self.state().base || !self.state().arrived(have) {
            return Ended::Over;
        }
        self.room.notify_one();
        let (mut read, mut write) = split(way);
        let (heard, over) = (Notify::new(), Notify::new());
        tokio::join!(
            async {
                self.hear(&mut read, game, &over).await;
                heard.notify_one();
            },
            async {
                let said = tokio::select! {
                    said = self.say(&mut write, have) => said.is_ok(),
                    () = heard.notified() => return,
                };
                if said {
                    let _ = write.shutdown().await;
                    let _ = timeout(Duration::from_secs(2), heard.notified()).await;
                }
                over.notify_one();
            }
        );
        if self.state().done() {
            Ended::Over
        } else {
            Ended::Lost
        }
    }

    /// Sends what the game said from `at` on, and how much was received. Returns once nothing is left.
    async fn say(&self, way: &mut (impl AsyncWrite + Unpin), mut at: u64) -> std::io::Result<()> {
        let mut tick = interval(Duration::from_secs(1));
        let (mut told, mut due) = (0, true);
        loop {
            let (data, end, received, done) = {
                let state = self.state();
                at = at.max(state.base);
                let from = ((at - state.base) as usize).min(state.out.len());
                let to = (from + LARGEST).min(state.out.len());
                let data: Vec<u8> = state.out.range(from..to).copied().collect();
                let end = data.is_empty() && state.out_ended && at < state.said();
                due |= state.received - told >= ACK_AFTER
                    || state.done()
                    || state.in_ended && state.received != told;
                (data, end, state.received, state.done())
            };
            if due {
                frame(way, ACK, &received.to_be_bytes()).await?;
                (told, due) = (received, false);
            }
            if done {
                return Ok(());
            }
            if !data.is_empty() {
                frame(way, DATA, &data).await?;
                at += data.len() as u64;
                continue;
            }
            if end {
                frame(way, END, &[]).await?;
                at += 1;
            }
            tokio::select! {
                () = self.news.notified() => (),
                _ = tick.tick() => due = true,
            }
        }
    }

    /// Takes what the node says until the way breaks. What was given to the game is counted: `over` ends
    /// this only between two frames.
    async fn hear(&self, way: &mut (impl AsyncRead + Unpin), game: &mut OwnedWriteHalf, over: &Notify) {
        let mut buffer = vec![0; LARGEST];
        loop {
            let next = async {
                let kind = way.read_u8().await.ok()?;
                let size = way.read_u32().await.ok()? as usize;
                way.read_exact(buffer.get_mut(..size)?).await.ok()?;
                Some((kind, size))
            };
            let (kind, size) = tokio::select! {
                next = timeout(DEAF, next) => match next {
                    Ok(Some(next)) => next,
                    _ => return,
                },
                () = over.notified() => return,
            };
            let ended = self.state().in_ended;
            match (kind, <[u8; 8]>::try_from(&buffer[..size])) {
                (ACK, Ok(have)) => {
                    if !self.state().arrived(u64::from_be_bytes(have)) {
                        return;
                    }
                    self.room.notify_one();
                }
                (DATA, _) if !ended => {
                    // A game that has gone takes nothing more; what it said last still counts.
                    let _ = game.write_all(&buffer[..size]).await;
                    self.state().received += size as u64;
                }
                (END, _) if !ended && size == 0 => {
                    let _ = game.shutdown().await;
                    let mut state = self.state();
                    state.received += 1;
                    state.in_ended = true;
                }
                _ => return,
            }
            self.news.notify_one();
        }
    }
}

async fn frame(way: &mut (impl AsyncWrite + Unpin), kind: u8, data: &[u8]) -> std::io::Result<()> {
    let size = (data.len() as u32).to_be_bytes();
    way.write_all(&[&[kind], &size[..], data].concat()).await?;
    way.flush().await
}

/// Connects to a relay, and says how long one time there and back took.
async fn reach(relay: &Relay) -> Result<(Duration, Way)> {
    let tls = |e: native_tls::Error| Error::Said(format!("The relay cannot be trusted: {e}"));
    // Looked up first, so that only the way is measured.
    let mut at = tokio::net::lookup_host(&relay.address).await?;
    let Some(at) = at.next() else {
        return said("The address of the relay does not exist.");
    };
    let began = Instant::now();
    let stream = TcpStream::connect(at).await?;
    let took = began.elapsed();
    stream.set_nodelay(true)?;
    // Nobody vouches for its certificate and it has no name: ModKitsu said which one it is, and that is
    // compared below, before anything is sent.
    let connector = native_tls::TlsConnector::builder()
        .danger_accept_invalid_certs(true)
        .danger_accept_invalid_hostnames(true)
        .use_sni(false)
        .build()
        .map_err(tls)?;
    let stream = TlsConnector::from(connector)
        .connect("relay", stream)
        .await
        .map_err(tls)?;
    let shown = stream.get_ref().peer_certificate().map_err(tls)?;
    let shown = shown.map(|c| c.to_der()).transpose().map_err(tls)?;
    let pin = |der: Vec<u8>| Sha256::digest(der).iter().map(|b| format!("{b:02x}")).collect();
    if shown.map(pin) != Some(relay.pin.to_lowercase()) {
        return said("The relay is not the one that ModKitsu named.");
    }
    Ok((took, stream))
}

/// What a server of Minecraft sends to end a login with words.
fn farewell(why: &str) -> Vec<u8> {
    let sized = |bytes: &[u8]| {
        let (mut out, mut left) = (Vec::new(), bytes.len());
        while left > 127 {
            out.push((left & 127) as u8 | 128);
            left >>= 7;
        }
        out.push(left as u8);
        out.extend_from_slice(bytes);
        out
    };
    let text = serde_json::json!({ "text": why }).to_string();
    sized(&[&[0], &sized(text.as_bytes())[..]].concat())
}
