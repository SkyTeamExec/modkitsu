//! Joining a server that no port was opened for. The game connects to a door on this computer, and from
//! there it goes on through a relay of ModKitsu. Each connection needs a ticket, which is good for a minute
//! and for one time, so the door asks for one whenever the game comes.

use std::{convert::Infallible, time::Duration};

use futures_util::stream::{FuturesUnordered, StreamExt};
use serde::Deserialize;
use sha2::{Digest, Sha256};
use tokio::{
    io::{AsyncReadExt, AsyncWriteExt, copy_bidirectional},
    net::{TcpListener, TcpStream},
    time::timeout,
};
use tokio_native_tls::{TlsConnector, TlsStream, native_tls};

use crate::{Error, Result, modkitsu::ModKitsu, said};

/// What ModKitsu says to somebody who may join.
#[derive(Deserialize)]
pub struct Ticket {
    ticket: String,
    /// The least busy first.
    relays: Vec<Relay>,
}
#[derive(Deserialize)]
struct Relay {
    address: String,
    /// The SHA-256 of its certificate, in hexadecimal.
    pin: String,
}

pub struct Door {
    listener: TcpListener,
    server: String,
}

impl Door {
    /// Fails where nobody could join now, so that the game does not start in vain.
    pub async fn open(site: &ModKitsu, server: &str) -> Result<Self> {
        site.ticket(server).await?;
        Ok(Self {
            listener: TcpListener::bind("127.0.0.1:0").await?,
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
        loop {
            tokio::select! {
                came = self.listener.accept() => match came {
                    Ok((game, _)) => inside.push(self.carry(site, game)),
                    Err(_) => tokio::time::sleep(Duration::from_millis(200)).await,
                },
                Some(()) = inside.next() => (),
            }
        }
    }

    async fn carry(&self, site: &ModKitsu, mut game: TcpStream) {
        let way = async { through(site.ticket(&self.server).await?).await };
        match way.await {
            Ok(mut relay) => {
                let _ = game.set_nodelay(true);
                // However it ends, the game says so itself.
                let _ = copy_bidirectional(&mut game, &mut relay).await;
            }
            Err(why) => {
                let _ = game.write_all(&farewell(&why.to_string())).await;
                let _ = game.shutdown().await;
                // What the game still says is read, or the system would throw our words away.
                let mut rest = [0; 1024];
                let end = async { while matches!(game.read(&mut rest).await, Ok(1..)) {} };
                let _ = timeout(Duration::from_secs(2), end).await;
            }
        }
    }
}

/// Through the first relay that answers.
async fn through(ticket: Ticket) -> Result<TlsStream<TcpStream>> {
    let mut last = Error::Said("No relay can be reached.".into());
    for relay in &ticket.relays {
        let way = async {
            let mut way = reach(relay).await?;
            way.write_all(format!("{}\n", ticket.ticket).as_bytes()).await?;
            Ok(way)
        };
        match timeout(Duration::from_secs(8), way).await {
            Ok(Ok(way)) => return Ok(way),
            Ok(Err(cause)) => last = cause,
            Err(_) => last = Error::Said("The relay does not answer.".into()),
        }
    }
    Err(last)
}

async fn reach(relay: &Relay) -> Result<TlsStream<TcpStream>> {
    let tls = |e: native_tls::Error| Error::Said(format!("The relay cannot be trusted: {e}"));
    let stream = TcpStream::connect(&relay.address).await?;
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
    Ok(stream)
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
