//! The account on ModKitsu, which is not the one of the game.

use std::collections::HashSet;
use std::time::Duration;

use futures_util::{SinkExt, StreamExt};
use reqwest::{Client, Method, StatusCode, Url};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use tokio_tungstenite::{
    WebSocketStream,
    tungstenite::{
        Message,
        handshake::{client::generate_key, derive_accept_key},
        protocol::Role,
    },
};

use crate::{
    Error, Result,
    loopback::Loopback,
    offline::Lease,
    relay::{Ticket, WORLD},
    said,
    secrets::Secrets,
    share::{Contents, Entry},
};

const TOKEN: &str = "modkitsu";
/// What tokens may not do, such as changing the nickname, needs a session as in a browser.
const SESSION: &str = "modkitsu-session";
/// Whose the token is, so that this is also known without a connection.
const ACCOUNT: &str = "modkitsu-account";
/// Who the token is for, whole, to be shown beside the others.
const ME: &str = "modkitsu-me";
/// Ids of the accounts that wait their turn; each is kept under `modkitsu:<id>`.
const OTHERS: &str = "modkitsu-others";
const COOKIE: &str = "__Host-session";

pub struct ModKitsu {
    pub client: Client,
    pub site: String,
    pub secrets: Secrets,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Friend {
    pub user_id: String,
    #[serde(default)]
    pub name: String,
    /// friend; asked, by the one signed in; asks, them.
    pub state: String,
    pub online: bool,
    pub playing: String,
    /// Of a world of theirs that can be joined, else empty.
    pub code: String,
    /// What the one signed in calls them, or empty.
    #[serde(default)]
    pub nickname: String,
    /// Of a friend who is not there now.
    #[serde(default)]
    pub last_seen: Option<String>,
    /// Which of the accounts signed in here this friend belongs to.
    #[serde(default)]
    pub via: String,
}

/// An account that is signed in here but not the one in use.
#[derive(Serialize, Deserialize)]
struct Parked {
    token: String,
    session: String,
    me: Me,
}

#[derive(Debug, Serialize)]
pub struct Saved {
    #[serde(flatten)]
    pub me: Me,
    pub active: bool,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Me {
    pub id: String,
    pub username: String,
    #[serde(default)]
    pub display_name: String,
    #[serde(default)]
    pub avatar_url: String,
    /// Until when the user name stays, if it was changed a short time ago.
    #[serde(default)]
    pub rename_after: Option<String>,
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Skin {
    pub id: String,
    pub name: String,
    pub slim: bool,
    /// "java" or "bedrock". A site that does not know yet has only the first.
    #[serde(default = "java")]
    pub edition: String,
    pub active: bool,
    /// The address of its PNG on the site.
    pub url: String,
}

fn java() -> String {
    "java".into()
}

/// What a page asks of the API, as the site itself would.
#[derive(Debug, Deserialize)]
pub struct Asked {
    pub method: String,
    /// After `/v1/`.
    pub path: String,
    #[serde(default)]
    pub query: String,
    /// The type of the body.
    #[serde(default)]
    pub kind: String,
    #[serde(default)]
    pub body: Vec<u8>,
}

#[derive(Debug, Serialize)]
pub struct Answered {
    pub status: u16,
    pub body: String,
}

/// All that pages may ask for in the name of whoever is signed in, where `*` is one name or id. They also
/// show texts of others, so what only administrators and moderators do stays in the browser.
#[rustfmt::skip]
const ALLOWED: &[(&str, &[&str])] = &[
    ("auth/mfa", &["POST"]),
    ("auth/providers", &["GET"]),
    ("collections", &["GET", "POST"]),
    ("collections/*", &["GET", "PATCH", "DELETE"]),
    ("collections/*/projects/*", &["PUT", "DELETE"]),
    ("comments/*", &["DELETE"]),
    ("content/search", &["GET"]),
    ("content/skins", &["GET"]),
    ("followers", &["GET"]),
    ("logs", &["POST"]),
    ("logs/*", &["GET", "DELETE"]),
    ("news", &["GET"]),
    ("news/*", &["GET"]),
    ("me", &["GET", "PATCH", "DELETE"]),
    ("loaders", &["GET"]),
    ("loaders/*/versions", &["GET"]),
    ("me/accounts", &["GET"]),
    ("me/accounts/*", &["DELETE"]),
    ("me/avatar", &["PUT", "DELETE"]),
    ("me/capes", &["GET", "POST"]),
    ("me/capes/active", &["PUT", "DELETE"]),
    ("me/capes/*", &["DELETE"]),
    ("me/follows", &["GET"]),
    ("me/logs", &["GET"]),
    ("me/invitations", &["GET"]),
    ("me/mfa/totp", &["POST", "DELETE"]),
    ("me/mfa/totp/confirm", &["POST"]),
    ("me/invoices", &["GET"]),
    ("me/invoices/*/capture", &["POST"]),
    ("me/invoices/*/pay", &["POST"]),
    ("me/modrinth/projects", &["GET"]),
    ("me/modrinth/projects/*/copy", &["POST"]),
    ("me/notification-preferences", &["GET", "PUT"]),
    ("me/webhook", &["GET", "PUT", "DELETE"]),
    ("me/notifications", &["GET"]),
    ("me/notifications/read", &["POST"]),
    // Without a name: ModKitsu says which one it is.
    ("me/offline-lease", &["POST"]),
    ("me/organizations", &["GET"]),
    ("me/payouts", &["POST"]),
    ("me/payouts/*", &["DELETE"]),
    ("me/projects", &["GET"]),
    ("me/revenue", &["GET"]),
    ("me/plan", &["GET"]),
    ("me/server-invitations", &["GET"]),
    ("me/server-invitations/*", &["DELETE"]),
    ("me/server-invitations/*/accept", &["POST"]),
    ("me/sessions", &["GET", "DELETE"]),
    ("me/sessions/*", &["DELETE"]),
    ("me/subscription", &["POST", "DELETE"]),
    ("me/tokens", &["GET", "POST"]),
    ("me/tokens/*", &["DELETE"]),
    ("moderation/decisions/*/appeal", &["POST"]),
    ("moderation/projects/*/decisions", &["GET"]),
    ("moderation/versions/*/decisions", &["GET"]),
    ("nodes", &["GET"]),
    ("nodes/enrollments", &["POST"]),
    ("nodes/*", &["GET", "PATCH", "DELETE"]),
    ("nodes/*/members", &["GET", "POST"]),
    ("nodes/*/members/*", &["PATCH", "DELETE"]),
    ("nodes/*/metrics", &["GET"]),
    ("nodes/*/update", &["POST"]),
    ("organizations", &["POST"]),
    ("organizations/*", &["GET", "PATCH", "DELETE"]),
    ("organizations/*/members", &["PUT"]),
    ("organizations/*/members/*", &["DELETE"]),
    ("organizations/*/members/accept", &["POST"]),
    ("organizations/*/projects/*", &["PUT", "DELETE"]),
    ("organizations/*/uploads", &["POST"]),
    ("plans", &["GET"]),
    ("play", &["GET"]),
    ("play/*", &["GET"]),
    ("play/*/mods", &["GET"]),
    ("play/*/request", &["POST"]),
    ("projects", &["GET", "POST"]),
    ("projects/*", &["GET", "PATCH", "DELETE"]),
    ("projects/*/comments", &["GET", "POST"]),
    ("projects/*/follow", &["GET", "PUT", "DELETE"]),
    ("projects/*/images/*", &["DELETE"]),
    ("projects/*/members", &["GET", "PUT"]),
    ("projects/*/members/*", &["DELETE"]),
    ("projects/*/members/accept", &["POST"]),
    ("projects/*/similar", &["GET"]),
    ("projects/*/stats", &["GET"]),
    ("projects/*/uploads", &["POST"]),
    ("projects/*/versions", &["GET", "POST"]),
    ("reports", &["POST"]),
    ("search", &["GET"]),
    ("season", &["GET"]),
    ("servers", &["GET", "POST"]),
    ("servers/*", &["GET", "PATCH", "DELETE"]),
    ("servers/*/client-files", &["GET", "PUT"]),
    ("servers/*/console", &["POST"]),
    ("servers/*/content", &["GET", "POST", "PATCH", "DELETE"]),
    ("servers/*/content/updates", &["GET"]),
    ("servers/*/files", &["GET", "POST"]),
    ("servers/*/members", &["GET", "POST"]),
    ("servers/*/members/*", &["PATCH", "DELETE"]),
    ("servers/*/metrics", &["GET"]),
    ("servers/*/page", &["GET", "PUT"]),
    ("servers/*/page/code", &["POST"]),
    ("servers/*/pictures/*", &["PUT", "DELETE"]),
    ("servers/*/power", &["POST"]),
    ("servers/*/reinstall", &["POST"]),
    ("servers/*/requests", &["GET"]),
    ("servers/*/requests/*", &["POST", "DELETE"]),
    ("servers/*/snapshots", &["GET", "POST"]),
    ("servers/*/snapshots/*", &["DELETE"]),
    ("servers/*/snapshots/*/restore", &["POST"]),
    ("listings", &["GET", "POST"]),
    ("listings/*", &["DELETE"]),
    ("listings/*/verify", &["POST"]),
    ("tags", &["GET"]),
    ("uploads/*/complete", &["POST"]),
    ("me/friends", &["GET"]),
    ("me/friends/*", &["PUT", "DELETE"]),
    ("users/*", &["GET"]),
    ("users/*/skin", &["GET"]),
    ("versions/*/submit", &["POST"]),
    ("versions/*/uploads", &["POST"]),
];

/// A name or id of ours, the longest of which is a SHA-512. Nothing in it can lead to another address.
fn name(part: &str) -> bool {
    let plain = |b: u8| b.is_ascii_alphanumeric() || b == b'-' || b == b'_';
    (1..=128).contains(&part.len()) && part.bytes().all(plain)
}

fn allowed(method: &str, path: &str) -> bool {
    let parts: Vec<&str> = path.split('/').collect();
    parts.iter().all(|p| name(p))
        && ALLOWED.iter().any(|(known, methods)| {
            let known: Vec<&str> = known.split('/').collect();
            methods.contains(&method)
                && known.len() == parts.len()
                && known.iter().zip(&parts).all(|(k, p)| *k == "*" || k == p)
        })
}

/// An answer that is what was asked for, or what the site has against it.
pub(crate) async fn well(answer: reqwest::Response) -> Result<reqwest::Response> {
    if answer.status() == StatusCode::UNAUTHORIZED {
        return said("Sign in to ModKitsu first.");
    }
    if answer.status().is_success() {
        return Ok(answer);
    }
    let status = answer.status();
    let problem: Value = answer.json().await.unwrap_or_default();
    match problem["detail"].as_str() {
        Some(why) => said(format!("ModKitsu refused: {why}.")),
        None => said(format!("ModKitsu answered {status}.")),
    }
}

/// Takes the events of a console apart, of which each is one line. They come in pieces of any size.
#[derive(Default)]
pub struct Lines(Vec<u8>);

impl Lines {
    pub fn take(&mut self, piece: &[u8]) -> Vec<String> {
        self.0.extend_from_slice(piece);
        let Some(end) = self.0.iter().rposition(|b| *b == b'\n') else {
            // No line of a console is as long as this.
            if self.0.len() > 1 << 20 {
                self.0.clear();
            }
            return Vec::new();
        };
        let whole: Vec<u8> = self.0.drain(..=end).collect();
        String::from_utf8_lossy(&whole)
            .lines()
            .filter_map(|line| Some(line.strip_prefix("data: ")?.to_owned()))
            .collect()
    }
}

/// The open connection of `ModKitsu::live`.
pub struct Live(WebSocketStream<reqwest::Upgraded>);

/// What came over it.
#[derive(Debug, PartialEq, Eq)]
pub enum Heard {
    News(String),
    /// The site ended it, with this code.
    End(u16),
}

impl Live {
    pub async fn ask(&mut self, what: String) -> Result<()> {
        let sent = self.0.send(Message::text(what)).await;
        sent.map_err(|e| Error::Said(e.to_string()))
    }

    /// Nothing is lost if this is given up while it waits.
    pub async fn next(&mut self) -> Result<Heard> {
        loop {
            // The site says at least every 25 seconds that it is still there.
            let came = tokio::time::timeout(Duration::from_secs(60), self.0.next()).await;
            match came.map_err(|_| Error::Said("ModKitsu went silent.".into()))? {
                Some(Ok(Message::Text(text))) => return Ok(Heard::News(text.to_string())),
                Some(Ok(Message::Close(why))) => {
                    return Ok(Heard::End(why.map_or(1005, |why| why.code.into())));
                }
                Some(Ok(_)) => {}
                Some(Err(cause)) => return said(cause.to_string()),
                None => return Ok(Heard::End(1006)),
            }
        }
    }
}

/// The session that an answer sets, which is empty where it ends.
/// One person, whichever account knows them: the closest tie counts, and being there counts from any.
/// The friends whose world is open now and was not at the last look. `seen` keeps those codes.
pub fn opened<'a>(seen: &mut HashSet<String>, friends: &'a [Friend]) -> Vec<&'a Friend> {
    let open = |f: &&Friend| f.state == "friend" && !f.code.is_empty();
    let news = friends.iter().filter(open).filter(|f| !seen.contains(&f.code));
    let news = news.collect();
    *seen = friends.iter().filter(open).map(|f| f.code.clone()).collect();
    news
}

fn merge(all: &mut Vec<Friend>, new: Friend) {
    let close = |f: &Friend| match f.state.as_str() {
        "friend" => 2,
        "asks" => 1,
        _ => 0,
    };
    let Some(known) = all.iter_mut().find(|f| f.user_id == new.user_id) else {
        all.push(new);
        return;
    };
    if close(&new) > close(known) || (close(&new) == close(known) && new.online && !known.online) {
        *known = new;
    }
}

fn session_of(answer: &reqwest::Response) -> Option<String> {
    answer.headers().get_all("set-cookie").iter().find_map(|c| {
        let (name, rest) = c.to_str().ok()?.split_once('=')?;
        (name == COOKIE).then(|| rest.split(';').next().unwrap_or_default().to_owned())
    })
}

impl ModKitsu {
    fn url(&self, path: &str) -> String {
        format!("{}{path}", self.site)
    }

    fn token(&self) -> Result<String> {
        self.secrets
            .get(TOKEN)
            .map_or_else(|| said("Sign in to ModKitsu first."), Ok)
    }

    async fn send(&self, request: reqwest::RequestBuilder) -> Result<reqwest::Response> {
        let answer = self.answer(request, false).await?;
        answer.map_or_else(|| said("ModKitsu refused: no such resource."), Ok)
    }

    /// Like `send`; where `missing` allows it, what does not exist is `None`.
    async fn answer(
        &self,
        request: reqwest::RequestBuilder,
        missing: bool,
    ) -> Result<Option<reqwest::Response>> {
        let request = request
            .bearer_auth(self.token()?)
            .timeout(Duration::from_secs(30));
        let answer = request.send().await?;
        if answer.status() == StatusCode::UNAUTHORIZED {
            // The site has forgotten it too.
            self.secrets.forget(TOKEN);
            return said("ModKitsu no longer knows this launcher. Sign in again.");
        }
        if missing && answer.status() == StatusCode::NOT_FOUND {
            return Ok(None);
        }
        if answer.status().is_client_error() {
            let problem: Value = answer.json().await.unwrap_or_default();
            if problem["code"] == "insufficient_scope" {
                // Signed in by a launcher that did less.
                return said("Sign out of ModKitsu and in again: this sign-in does not allow it yet.");
            }
            return said(format!(
                "ModKitsu refused: {}.",
                problem["detail"].as_str().unwrap_or("no reason given")
            ));
        }
        Ok(Some(answer.error_for_status()?))
    }

    /// A question like the site would send it, with the session that only this side knows.
    async fn as_page(&self, method: Method, url: Url) -> Result<reqwest::RequestBuilder> {
        let session = self.secrets.get(SESSION);
        let with = |request: reqwest::RequestBuilder| match &session {
            Some(session) => request.header("cookie", format!("{COOKIE}={session}")),
            None => request,
        };
        let request = with(self.client.request(method.clone(), url));
        if method == Method::GET {
            return Ok(request);
        }
        // An answer without a proof, as to nobody, makes the site refuse what follows.
        let me = with(self.client.get(self.url("/v1/me"))).timeout(Duration::from_secs(30));
        let me: Value = me.send().await?.json().await.unwrap_or_default();
        Ok(request.header("x-csrf-token", me["csrf_token"].as_str().unwrap_or_default()))
    }

    /// Something of a server that no page asks for by itself: what comes back is long, or not for it.
    async fn of_server(
        &self,
        method: Method,
        id: &str,
        part: &str,
        query: &str,
    ) -> Result<reqwest::RequestBuilder> {
        if !name(id) {
            return said("This is no server of ModKitsu.");
        }
        let mut url = Url::parse(&self.url(&format!("/v1/servers/{id}/{part}")))
            .map_err(|e| Error::Said(e.to_string()))?;
        url.set_query((!query.is_empty()).then_some(query));
        self.as_page(method, url).await
    }

    /// What others see of a server, by its code. `part` is ours and begins with a slash.
    pub(crate) async fn about_server(&self, code: &str, part: &str) -> Result<reqwest::RequestBuilder> {
        if !name(code) {
            return said("This is no server of ModKitsu.");
        }
        let url = Url::parse(&self.url(&format!("/v1/play/{code}{part}")));
        self.as_page(Method::GET, url.map_err(|e| Error::Said(e.to_string()))?)
            .await
    }

    /// The way into a server through a relay, once.
    pub(crate) async fn ticket(&self, server: &str) -> Result<Ticket> {
        let request = match server.strip_prefix(WORLD) {
            Some(code) if name(code) => {
                self.of_shared(Method::POST, &format!("/v1/worlds/{code}/join"))
                    .await?
            }
            Some(_) => return said("This is no code of a world."),
            None => self.of_server(Method::POST, server, "relay-ticket", "").await?,
        };
        let answer = request.timeout(Duration::from_secs(15)).send().await?;
        Ok(well(answer).await?.json().await?)
    }

    /// A code for a world of this computer, and the way to open it.
    pub(crate) async fn open_world(&self) -> Result<Ticket> {
        let request = self.of_shared(Method::POST, "/v1/worlds").await?;
        Ok(well(request.send().await?).await?.json().await?)
    }

    /// What a server writes, for as long as somebody reads it: `Lines` takes it apart.
    pub async fn console(&self, server: &str) -> Result<reqwest::Response> {
        well(
            self.of_server(Method::GET, server, "console", "")
                .await?
                .send()
                .await?,
        )
        .await
    }

    /// Hears what changes, of whoever is signed in and of what is asked for.
    pub async fn live(&self) -> Result<Live> {
        // The way through a proxy and the certificates are those of all else, so reqwest opens it.
        // Over HTTP/2, which the site would choose, there is no such upgrade.
        let client = reqwest::Client::builder()
            .http1_only()
            .connect_timeout(Duration::from_secs(15))
            .build()?;
        let key = generate_key();
        let mut request = client
            .get(self.url("/v1/live"))
            .header("connection", "Upgrade")
            .header("upgrade", "websocket")
            .header("sec-websocket-version", "13")
            .header("sec-websocket-key", &key);
        if let Some(session) = self.secrets.get(SESSION) {
            request = request.header("cookie", format!("{COOKIE}={session}"));
        }
        let answer = tokio::time::timeout(Duration::from_secs(30), request.send())
            .await
            .map_err(|_| Error::Said("ModKitsu does not answer.".into()))??;
        let proof = answer.headers().get("sec-websocket-accept");
        let proven = proof.is_some_and(|p| p.as_bytes() == derive_accept_key(key.as_bytes()).as_bytes());
        if answer.status() != StatusCode::SWITCHING_PROTOCOLS || !proven {
            return said("ModKitsu tells of no changes now.");
        }
        let stream = answer.upgrade().await?;
        Ok(Live(
            WebSocketStream::from_raw_socket(stream, Role::Client, None).await,
        ))
    }

    /// A file on a server. `query` names it, as `path=`.
    pub async fn server_file(&self, server: &str, query: &str) -> Result<reqwest::Response> {
        let request = self
            .of_server(Method::GET, server, "files/content", query)
            .await?;
        well(request.send().await?).await
    }

    /// A snapshot of a server, which its node reads out as one archive.
    pub async fn snapshot(&self, server: &str, snapshot: &str) -> Result<reqwest::Response> {
        if !name(snapshot) {
            return said("This is no snapshot.");
        }
        let part = format!("snapshots/{snapshot}/content");
        let request = self.of_server(Method::GET, server, &part, "").await?;
        well(request.send().await?).await
    }

    pub async fn put_server_file(&self, server: &str, query: &str, content: Vec<u8>) -> Result<()> {
        let request = self
            .of_server(Method::PUT, server, "files/content", query)
            .await?;
        let request = request
            .header("content-type", "application/octet-stream")
            .body(content);
        well(request.send().await?).await.map(drop)
    }

    /// Asks the API like the site does, with the session that only this side knows.
    pub async fn ask(&self, asked: Asked) -> Result<Answered> {
        let Asked {
            method,
            path,
            query,
            kind,
            body,
        } = asked;
        if !allowed(&method, &path) {
            return said("This is only possible on the site.");
        }
        let mut url =
            Url::parse(&self.url(&format!("/v1/{path}"))).map_err(|e| Error::Said(e.to_string()))?;
        url.set_query((!query.is_empty()).then_some(&query));
        // To complete an upload the site reads the whole file, and what is put on a server is
        // downloaded there first, with all it needs.
        let long = path.ends_with("/complete") || path.ends_with("/content");
        let patience = Duration::from_secs(if long { 300 } else { 30 });
        let method = Method::from_bytes(method.as_bytes()).map_err(|e| Error::Said(e.to_string()))?;
        let mut request = self.as_page(method, url).await?.timeout(patience);
        if !body.is_empty() {
            request = request.header("content-type", kind).body(body);
        }
        let answer = request.send().await?;
        // It is another one after a second step, and none once the account is deleted.
        match session_of(&answer) {
            Some(new) if new.is_empty() => {
                self.secrets.forget(SESSION);
                self.secrets.forget(TOKEN);
            }
            Some(new) => self.secrets.set(SESSION, &new),
            None if answer.status() == StatusCode::UNAUTHORIZED => self.secrets.forget(SESSION),
            None => (),
        }
        Ok(Answered {
            status: answer.status().as_u16(),
            body: answer.text().await?,
        })
    }

    /// Sends a file to the address that the site gave for it, which is always one of its own.
    pub async fn send_file(&self, url: &str, file: Vec<u8>) -> Result<()> {
        let host = |url: &str| {
            let url = Url::parse(url).ok()?;
            Some((url.scheme().to_owned(), url.host_str()?.to_owned()))
        };
        let (Some((scheme, to)), Some((ours, site))) = (host(url), host(&self.site)) else {
            return said("This is no address of ModKitsu.");
        };
        if scheme != ours || (to != site && !to.ends_with(&format!(".{site}"))) {
            return said("This is no address of ModKitsu.");
        }
        self.client
            .put(url)
            .header("content-type", "application/octet-stream")
            .body(file)
            .send()
            .await?
            .error_for_status()?;
        Ok(())
    }

    /// Signs in with the browser, where somebody signed in to the site allows it.
    pub async fn sign_in(&self, open: impl FnOnce(&str) -> Result<()>) -> Result<Me> {
        let back = Loopback::new().await?;
        let port = back.port.to_string();
        let query = [
            ("port", port.as_str()),
            ("state", &back.state),
            ("challenge", &back.challenge()),
            ("site", "1"),
        ];
        let address = Url::parse_with_params(&self.url("/launcher/connect"), query);
        open(address.map_err(|e| Error::Said(e.to_string()))?.as_str())?;
        let code = back.code().await?;
        let system = match std::env::consts::OS {
            "windows" => "Windows",
            "macos" => "macOS",
            _ => "Linux",
        };
        let body = json!({"code": code, "verifier": back.verifier, "system": system});
        let answer = self
            .client
            .post(self.url("/v1/auth/launcher/token"))
            .json(&body)
            .send()
            .await?;
        if answer.status().is_client_error() {
            return said("ModKitsu did not accept the sign-in. Try again.");
        }
        #[derive(Deserialize)]
        struct Given {
            token: String,
        }
        let session = session_of(&answer);
        let given: Given = answer.error_for_status()?.json().await?;
        // The one before waits its turn. Who this one is, is not known until `me`.
        if let Some(before) = self.current() {
            self.park(&before);
        }
        self.secrets.forget(ME);
        self.secrets.forget(SESSION);
        self.secrets.forget(ACCOUNT);
        self.secrets.set(TOKEN, &given.token);
        if let Some(session) = session {
            self.secrets.set(SESSION, &session);
        }
        match self.me().await? {
            Some(me) => {
                // Signed in again as one who waited.
                self.unpark(&me.id);
                Ok(me)
            }
            None => said("ModKitsu did not accept the sign-in. Try again."),
        }
    }

    /// Who is signed in, if anybody.
    pub async fn me(&self) -> Result<Option<Me>> {
        if self.secrets.get(TOKEN).is_none() {
            return Ok(None);
        }
        // Launchers before 0.8 did not keep one, and it ends after a month.
        if self.secrets.get(SESSION).is_none() {
            let _ = self.sign_out().await;
            return Ok(None);
        }
        match self.send(self.client.get(self.url("/v1/me"))).await {
            Ok(answer) => {
                let mut me: Me = answer.json().await?;
                self.secrets.set(ACCOUNT, &me.id);
                if me.avatar_url.starts_with('/') {
                    me.avatar_url = self.url(&me.avatar_url);
                }
                if let Ok(kept) = serde_json::to_string(&me) {
                    self.secrets.set(ME, &kept);
                }
                Ok(Some(me))
            }
            // It was ended on the site.
            Err(Error::Said(_)) if self.secrets.get(TOKEN).is_none() => Ok(None),
            Err(problem) => Err(problem),
        }
    }

    /// The token and the session stop working even if somebody has a copy of them.
    pub async fn sign_out(&self) -> Result<()> {
        let mut end = self.client.delete(self.url("/v1/auth/launcher/token"));
        if let Some(session) = self.secrets.get(SESSION) {
            end = end.json(&json!({"session": session}));
        }
        let ended = self.send(end).await;
        self.secrets.forget(TOKEN);
        self.secrets.forget(SESSION);
        self.secrets.forget(ACCOUNT);
        self.secrets.forget(ME);
        if let Some(next) = self.others().first() {
            self.activate(next);
        }
        match ended {
            Err(Error::Http(_)) => said(
                "You are signed out here, but ModKitsu could not be told. End it on the site under Settings, API tokens.",
            ),
            _ => Ok(()),
        }
    }

    /// The id of who is signed in, as ModKitsu said last.
    pub fn account(&self) -> Option<String> {
        self.secrets.get(TOKEN)?;
        self.secrets.get(ACCOUNT)
    }

    fn waiting(&self) -> Vec<String> {
        let ids = self.secrets.get(OTHERS).unwrap_or_default();
        ids.split(',').filter(|id| name(id)).map(str::to_owned).collect()
    }

    fn others(&self) -> Vec<Parked> {
        let kept = |id: String| self.secrets.get(&format!("modkitsu:{id}"));
        let all = self.waiting().into_iter().filter_map(kept);
        all.filter_map(|text| serde_json::from_str(&text).ok()).collect()
    }

    /// The account in use, if there is a whole one.
    fn current(&self) -> Option<Parked> {
        Some(Parked {
            token: self.secrets.get(TOKEN)?,
            session: self.secrets.get(SESSION)?,
            me: serde_json::from_str(&self.secrets.get(ME)?).ok()?,
        })
    }

    fn park(&self, who: &Parked) {
        let id = &who.me.id;
        let Ok(text) = serde_json::to_string(who) else {
            return;
        };
        self.secrets.set(&format!("modkitsu:{id}"), &text);
        let mut ids = self.waiting();
        if !ids.contains(id) {
            ids.push(id.clone());
            self.secrets.set(OTHERS, &ids.join(","));
        }
    }

    fn unpark(&self, id: &str) {
        self.secrets.forget(&format!("modkitsu:{id}"));
        let mut ids = self.waiting();
        ids.retain(|other| other != id);
        self.secrets.set(OTHERS, &ids.join(","));
    }

    fn activate(&self, who: &Parked) {
        self.unpark(&who.me.id);
        self.secrets.set(TOKEN, &who.token);
        self.secrets.set(SESSION, &who.session);
        self.secrets.set(ACCOUNT, &who.me.id);
        if let Ok(me) = serde_json::to_string(&who.me) {
            self.secrets.set(ME, &me);
        }
    }

    /// Everybody signed in here, the one in use first.
    pub fn accounts(&self) -> Vec<Saved> {
        let saved = |who: Parked, active| Saved { me: who.me, active };
        let current = self.current().map(|who| saved(who, true));
        let others = self.others().into_iter().map(|who| saved(who, false));
        current.into_iter().chain(others).collect()
    }

    /// Makes one who waits the one in use.
    pub fn switch(&self, id: &str) -> Result<()> {
        let Some(next) = self.others().into_iter().find(|who| who.me.id == id) else {
            return said("This account is not signed in here.");
        };
        if let Some(before) = self.current() {
            self.park(&before);
        }
        self.activate(&next);
        Ok(())
    }

    /// The site as one who waits, to act for them without changing who is in use.
    fn as_other(&self, who: &Parked) -> ModKitsu {
        let secrets = Secrets::in_memory();
        secrets.set(TOKEN, &who.token);
        secrets.set(SESSION, &who.session);
        secrets.set(ACCOUNT, &who.me.id);
        ModKitsu {
            client: self.client.clone(),
            site: self.site.clone(),
            secrets,
        }
    }

    /// Whoever `via` means, where it is not the account in use.
    fn acting(&self, via: &str) -> Result<Option<ModKitsu>> {
        if via.is_empty() || self.account().as_deref() == Some(via) {
            return Ok(None);
        }
        let other = self.others().into_iter().find(|who| who.me.id == via);
        match other {
            Some(who) => Ok(Some(self.as_other(&who))),
            None => said("This account is not signed in here."),
        }
    }

    /// The offline name of who is signed in, signed for a while. ModKitsu chooses it, so none is asked for.
    pub(crate) async fn offline_lease(&self, nonce: &str) -> Result<Lease> {
        let request = self
            .client
            .post(self.url("/v1/me/offline-lease"))
            .json(&json!({"nonce": nonce}));
        Ok(self.send(request).await?.json().await?)
    }

    /// A shared instance, for whoever has its code. Asked as somebody who is signed in where one is,
    /// so that it is known to be theirs.
    pub async fn shared(&self, code: &str) -> Result<(Entry, Contents, bool)> {
        if !name(code) {
            return said("This is no code of a shared instance.");
        }
        let url = Url::parse(&self.url(&format!("/v1/shared-instances/{code}")))
            .map_err(|e| Error::Said(e.to_string()))?;
        let answer = self.as_page(Method::GET, url).await?;
        let answer = answer.timeout(Duration::from_secs(30)).send().await?;
        if answer.status() == StatusCode::NOT_FOUND {
            return said("Nothing is shared under this code.");
        }
        #[derive(Deserialize)]
        struct Given {
            #[serde(flatten)]
            entry: Entry,
            #[serde(flatten)]
            contents: Contents,
            mine: bool,
        }
        let given: Given = well(answer).await?.json().await?;
        Ok((given.entry, given.contents, given.mine))
    }

    async fn of_shared(&self, method: Method, path: &str) -> Result<reqwest::RequestBuilder> {
        let url = Url::parse(&self.url(path)).map_err(|e| Error::Said(e.to_string()))?;
        Ok(self.as_page(method, url).await?.timeout(Duration::from_secs(30)))
    }

    /// Shares it under a code of its own, or says anew what the one with `id` is made of.
    pub async fn share(&self, id: Option<&str>, what: &Contents) -> Result<Entry> {
        let request = match id {
            None => self.of_shared(Method::POST, "/v1/shared-instances").await?,
            Some(id) if name(id) => {
                self.of_shared(Method::PUT, &format!("/v1/shared-instances/{id}"))
                    .await?
            }
            Some(_) => return said("This is no shared instance."),
        };
        Ok(well(request.json(what).send().await?).await?.json().await?)
    }

    pub async fn unshare(&self, id: &str) -> Result<()> {
        if !name(id) {
            return said("This is no shared instance.");
        }
        let request = self
            .of_shared(Method::DELETE, &format!("/v1/shared-instances/{id}"))
            .await?;
        well(request.send().await?).await.map(drop)
    }

    pub async fn my_shared(&self) -> Result<Vec<Entry>> {
        #[derive(Deserialize)]
        struct List {
            items: Vec<Entry>,
        }
        let request = self.of_shared(Method::GET, "/v1/me/shared-instances").await?;
        let list: List = well(request.send().await?).await?.json().await?;
        Ok(list.items)
    }

    /// Friends and requests of every account signed in here, each person once.
    pub async fn friends(&self) -> Result<Vec<Friend>> {
        let mut all = self.own_friends().await?;
        for other in self.others() {
            // One whose sign-in ended must not take the list of the others along.
            let Ok(theirs) = self.as_other(&other).own_friends().await else {
                continue;
            };
            for friend in theirs {
                merge(&mut all, friend);
            }
        }
        Ok(all)
    }

    /// Friends and requests of the account in use, without their names.
    pub async fn friend_list(&self) -> Result<Vec<Friend>> {
        #[derive(Deserialize)]
        struct List {
            items: Vec<Friend>,
        }
        let request = self.of_shared(Method::GET, "/v1/me/friends").await?;
        let list: List = well(request.send().await?).await?.json().await?;
        Ok(list.items)
    }

    /// Friends and requests, each with the name that identity has for them.
    async fn own_friends(&self) -> Result<Vec<Friend>> {
        let list = self.friend_list().await?;
        let via = self.account().unwrap_or_default();
        let items = list.into_iter().map(|f| Friend {
            via: via.clone(),
            ..f
        });
        let named = items.map(|mut friend| async move {
            // One who deleted their account keeps no name.
            if name(&friend.user_id) {
                friend.name = self.user(&friend.user_id).await.map(|u| u.1).unwrap_or_default();
            }
            friend
        });
        Ok(futures_util::future::join_all(named).await)
    }

    /// The id and the name of somebody, by either of them.
    pub async fn user(&self, who: &str) -> Result<(String, String)> {
        #[derive(Deserialize)]
        struct Person {
            id: String,
            username: String,
        }
        if !name(who) {
            return said("There is nobody of that name.");
        }
        let answer = self.client.get(self.url(&format!("/v1/users/{who}")));
        let answer = answer.timeout(Duration::from_secs(30)).send().await?;
        if answer.status() == StatusCode::NOT_FOUND {
            return said("There is nobody of that name.");
        }
        let person: Person = well(answer).await?.json().await?;
        Ok((person.id, person.username))
    }

    /// Asks somebody by their user name, or accepts who asked.
    pub async fn befriend(&self, username: &str, via: &str) -> Result<()> {
        if let Some(other) = self.acting(via)? {
            return Box::pin(other.befriend(username, "")).await;
        }
        let (id, _) = self.user(username.trim()).await?;
        let request = self
            .of_shared(Method::PUT, &format!("/v1/me/friends/{id}"))
            .await?;
        well(request.send().await?).await.map(drop)
    }

    pub async fn unfriend(&self, id: &str, via: &str) -> Result<()> {
        if let Some(other) = self.acting(via)? {
            return Box::pin(other.unfriend(id, "")).await;
        }
        if !name(id) {
            return said("There is nobody of that name.");
        }
        let request = self
            .of_shared(Method::DELETE, &format!("/v1/me/friends/{id}"))
            .await?;
        well(request.send().await?).await.map(drop)
    }

    /// Asks a friend into the world under `code`.
    pub async fn invite(&self, id: &str, via: &str, code: &str) -> Result<()> {
        if let Some(other) = self.acting(via)? {
            return Box::pin(other.invite(id, "", code)).await;
        }
        if !name(id) {
            return said("There is nobody of that name.");
        }
        let path = format!("/v1/me/friends/{id}/invite");
        let request = self.of_shared(Method::POST, &path).await?;
        let request = request.json(&json!({"kind": "world", "code": code}));
        well(request.send().await?).await.map(drop)
    }

    /// Says to friends that the launcher is open, or that it is not.
    pub async fn appear(&self, now: Option<(&str, &str)>) -> Result<()> {
        let request = match now {
            Some((playing, code)) => {
                let playing: String = playing.chars().take(80).collect();
                let request = self.of_shared(Method::PUT, "/v1/me/presence").await?;
                request.json(&json!({"playing": playing, "code": code}))
            }
            None => self.of_shared(Method::DELETE, "/v1/me/presence").await?,
        };
        well(request.send().await?).await.map(drop)
    }

    /// Whether somebody is signed in here, as far as is kept on this computer.
    pub fn signed_in(&self) -> bool {
        self.secrets.get(SESSION).is_some()
    }

    pub async fn skins(&self) -> Result<Vec<Skin>> {
        #[derive(Deserialize)]
        struct List {
            items: Vec<Skin>,
        }
        let list: List = self
            .send(self.client.get(self.url("/v1/me/skins")))
            .await?
            .json()
            .await?;
        let whole = |s: Skin| Skin {
            url: self.url(&s.url),
            ..s
        };
        Ok(list.items.into_iter().map(whole).collect())
    }

    pub async fn add_skin(&self, name: &str, slim: bool, edition: &str, png: Vec<u8>) -> Result<()> {
        let request = self.client.post(self.url("/v1/me/skins")).query(&[
            ("name", name),
            ("slim", if slim { "true" } else { "false" }),
            ("edition", edition),
        ]);
        self.send(request.header("content-type", "image/png").body(png))
            .await
            .map(drop)
    }

    pub async fn wear(&self, id: &str) -> Result<()> {
        self.send(
            self.client
                .put(self.url("/v1/me/skins/active"))
                .json(&json!({"id": id})),
        )
        .await
        .map(drop)
    }

    pub async fn delete_skin(&self, id: &str) -> Result<()> {
        let mut url = Url::parse(&self.url("/v1/me/skins")).map_err(|e| Error::Said(e.to_string()))?;
        if let Ok(mut parts) = url.path_segments_mut() {
            parts.push(id);
        }
        self.send(self.client.delete(url)).await.map(drop)
    }

    /// The picture of a skin, which is public.
    pub async fn picture(&self, skin: &Skin) -> Result<Vec<u8>> {
        Ok(self
            .client
            .get(&skin.url)
            .send()
            .await?
            .error_for_status()?
            .bytes()
            .await?
            .to_vec())
    }
}

#[cfg(test)]
mod news {
    #[test]
    fn a_world_is_news_once() {
        let friend = |code: &str| super::Friend {
            user_id: "1".into(),
            name: "kit".into(),
            state: "friend".into(),
            online: true,
            playing: String::new(),
            code: code.into(),
            nickname: String::new(),
            last_seen: None,
            via: String::new(),
        };
        let mut seen = Default::default();
        let open = [friend("ABCD2345")];
        assert_eq!(super::opened(&mut seen, &open).len(), 1);
        assert!(super::opened(&mut seen, &open).is_empty());
        assert!(super::opened(&mut seen, &[friend("")]).is_empty());
        assert_eq!(super::opened(&mut seen, &open).len(), 1);
    }
}
