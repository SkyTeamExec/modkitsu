#![allow(dead_code)]

use std::sync::{Arc, Mutex};

use tokio::{
    io::{AsyncReadExt, AsyncWriteExt},
    net::TcpListener,
};

#[derive(Clone, Debug)]
pub struct Request {
    pub method: String,
    /// With its query.
    pub path: String,
    pub head: String,
    pub body: String,
}

impl Request {
    pub fn header(&self, name: &str) -> Option<&str> {
        let line = self
            .head
            .lines()
            .find(|l| l.to_lowercase().starts_with(&format!("{name}:")))?;
        line.split_once(':').map(|(_, v)| v.trim())
    }
}

pub struct Answer {
    pub status: u16,
    pub body: Vec<u8>,
    /// Breaks the connection after so many bytes.
    pub cut: Option<usize>,
    pub cookie: Option<String>,
}

pub fn ok(body: impl Into<Vec<u8>>) -> Answer {
    Answer {
        status: 200,
        body: body.into(),
        cut: None,
        cookie: None,
    }
}
pub fn status(status: u16) -> Answer {
    Answer {
        status,
        body: Vec::new(),
        cut: None,
        cookie: None,
    }
}

/// A server on this computer; returns its address and what it was asked.
pub async fn serve(
    answer: impl Fn(&Request) -> Answer + Send + Sync + 'static,
) -> (String, Arc<Mutex<Vec<Request>>>) {
    let server = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", server.local_addr().unwrap());
    let asked = Arc::new(Mutex::new(Vec::new()));
    let (heard, answer) = (asked.clone(), Arc::new(answer));
    tokio::spawn(async move {
        loop {
            let (mut stream, _) = server.accept().await.unwrap();
            let (heard, answer) = (heard.clone(), answer.clone());
            tokio::spawn(async move {
                let mut bytes = Vec::new();
                let request = loop {
                    let mut buffer = [0; 8192];
                    let n = stream.read(&mut buffer).await.unwrap_or(0);
                    bytes.extend_from_slice(&buffer[..n]);
                    let text = String::from_utf8_lossy(&bytes).into_owned();
                    let Some((head, body)) = text.split_once("\r\n\r\n") else {
                        if n == 0 {
                            return;
                        }
                        continue;
                    };
                    let mut first = head.split(' ');
                    let request = Request {
                        method: first.next().unwrap().into(),
                        path: first.next().unwrap().into(),
                        head: head.into(),
                        body: body.into(),
                    };
                    let size = request.header("content-length").map_or(0, |l| l.parse().unwrap());
                    if n == 0 || request.body.len() >= size {
                        break request;
                    }
                };
                let Answer {
                    status,
                    body,
                    cut,
                    cookie,
                } = answer(&request);
                let cookie = cookie.map_or(String::new(), |c| format!("Set-Cookie: {c}\r\n"));
                heard.lock().unwrap().push(request);
                let head = format!(
                    "HTTP/1.1 {status} X\r\nContent-Length: {}\r\n{cookie}Connection: close\r\n\r\n",
                    body.len()
                );
                let _ = stream.write_all(head.as_bytes()).await;
                let _ = stream.write_all(&body[..cut.unwrap_or(body.len())]).await;
                let _ = stream.shutdown().await;
            });
        }
    });
    (url, asked)
}
