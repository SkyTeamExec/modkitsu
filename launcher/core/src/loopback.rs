//! Signing in happens in the browser, which comes back to an address on this computer.

use std::time::Duration;

use base64::{
    Engine,
    prelude::{BASE64_STANDARD, BASE64_URL_SAFE_NO_PAD},
};
use sha2::{Digest, Sha256};
use tokio::{
    io::{AsyncReadExt, AsyncWriteExt},
    net::{TcpListener, TcpStream},
};

use crate::{Error, Result, said};

const PATIENCE: Duration = Duration::from_secs(600);

pub(crate) fn random() -> Result<String> {
    let mut bytes = [0; 32];
    getrandom::fill(&mut bytes)
        .map_err(|e| Error::Said(format!("This computer gives no random numbers: {e}")))?;
    Ok(BASE64_URL_SAFE_NO_PAD.encode(bytes))
}

/// One attempt to sign in. Only who began it knows the verifier, so a code alone is worth nothing.
pub struct Loopback {
    listener: TcpListener,
    pub port: u16,
    pub state: String,
    pub verifier: String,
}

impl Loopback {
    pub async fn new() -> Result<Self> {
        let listener = TcpListener::bind("127.0.0.1:0").await?;
        let port = listener.local_addr()?.port();
        Ok(Self {
            listener,
            port,
            state: random()?,
            verifier: random()?,
        })
    }

    pub fn challenge(&self) -> String {
        BASE64_URL_SAFE_NO_PAD.encode(Sha256::digest(&self.verifier))
    }

    /// Waits for the browser to bring the code.
    pub async fn code(&self) -> Result<String> {
        let wait = async {
            loop {
                let (stream, _) = self.listener.accept().await?;
                // A connection that says nothing must not hold up the one that matters.
                let heard = tokio::time::timeout(Duration::from_secs(5), self.hear(stream)).await;
                if let Ok(Ok(Some(answer))) = heard {
                    return answer;
                }
            }
        };
        match tokio::time::timeout(PATIENCE, wait).await {
            Ok(answer) => answer,
            Err(_) => said("Signing in took too long. Try again."),
        }
    }

    async fn hear(&self, mut stream: TcpStream) -> Result<Option<Result<String>>> {
        let mut request = Vec::new();
        while !request.windows(2).any(|w| w == b"\r\n") && request.len() < 16 << 10 {
            let mut buffer = [0; 4096];
            match stream.read(&mut buffer).await? {
                0 => break,
                n => request.extend_from_slice(&buffer[..n]),
            }
        }
        let request = String::from_utf8_lossy(&request);
        let target = request
            .strip_prefix("GET ")
            .and_then(|r| r.split(' ').next())
            .unwrap_or_default();
        let url = reqwest::Url::parse(&format!("http://localhost{target}"));
        let of = |name: &str| {
            let url = url.as_ref().ok()?;
            url.query_pairs()
                .find(|(n, _)| n == name)
                .map(|(_, v)| v.into_owned())
        };
        let ours = of("state").as_deref() == Some(&self.state);
        let answer = match (ours, of("code")) {
            (true, Some(code)) => Some(Ok(code)),
            (true, None) => Some(said("Signing in was cancelled.")),
            _ => None,
        };
        // What comes next happens in the launcher and can still fail, so this does not say it is done.
        let (status, fox, title, words) = match &answer {
            Some(Ok(_)) => (
                "200 OK",
                &include_bytes!("../../../web/src/lib/fox/pictures/none/hello.webp")[..],
                "Go back to the launcher",
                "It finishes signing you in. You can close this page.",
            ),
            Some(Err(_)) => (
                "200 OK",
                &include_bytes!("../../../web/src/lib/fox/pictures/none/empty.webp")[..],
                "Signing in was cancelled",
                "Nothing has changed. Close this page and try again in the launcher whenever you like.",
            ),
            None => (
                "404 Not Found",
                &include_bytes!("../../../web/src/lib/fox/pictures/none/empty.webp")[..],
                "There is nothing here",
                "The launcher only listens here while you sign in.",
            ),
        };
        let page = include_str!("signed-in.html")
            .replace("{title}", title)
            .replace("{words}", words)
            .replace("{fox}", &BASE64_STANDARD.encode(fox));
        let head = format!(
            "HTTP/1.1 {status}\r\nContent-Type: text/html; charset=utf-8\r\n\
             Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; img-src data:\r\nContent-Length: {}\r\nCache-Control: no-store\r\n\
             Referrer-Policy: no-referrer\r\nConnection: close\r\n\r\n",
            page.len()
        );
        stream.write_all((head + &page).as_bytes()).await?;
        stream.shutdown().await?;
        Ok(answer)
    }
}
