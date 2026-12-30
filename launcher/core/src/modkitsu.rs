//! The account on ModKitsu, which is not the one of the game.

use std::time::Duration;

use reqwest::{Client, Method, StatusCode, Url};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

use crate::{Error, Result, loopback::Loopback, offline::Lease, said, secrets::Secrets};

const TOKEN: &str = "modkitsu";
/// What tokens may not do, such as changing the nickname, needs a session as in a browser.
const SESSION: &str = "modkitsu-session";
/// Whose the token is, so that this is also known without a connection.
const ACCOUNT: &str = "modkitsu-account";
const COOKIE: &str = "__Host-session";

pub struct ModKitsu {
    pub client: Client,
    pub site: String,
    pub secrets: Secrets,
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
    ("followers", &["GET"]),
    ("me", &["GET", "PATCH", "DELETE"]),
    ("me/accounts", &["GET"]),
    ("me/accounts/*", &["DELETE"]),
    ("me/avatar", &["PUT", "DELETE"]),
    ("me/capes", &["GET", "POST"]),
    ("me/capes/active", &["PUT", "DELETE"]),
    ("me/capes/*", &["DELETE"]),
    ("me/follows", &["GET"]),
    ("me/invitations", &["GET"]),
    ("me/mfa/totp", &["POST", "DELETE"]),
    ("me/mfa/totp/confirm", &["POST"]),
    ("me/modrinth/projects", &["GET"]),
    ("me/modrinth/projects/*/copy", &["POST"]),
    ("me/notification-preferences", &["GET", "PUT"]),
    ("me/notifications", &["GET"]),
    ("me/notifications/read", &["POST"]),
    // Without a name: ModKitsu says which one it is.
    ("me/offline-lease", &["POST"]),
    ("me/organizations", &["GET"]),
    ("me/payouts", &["POST"]),
    ("me/payouts/*", &["DELETE"]),
    ("me/projects", &["GET"]),
    ("me/revenue", &["GET"]),
    ("me/sessions", &["GET", "DELETE"]),
    ("me/sessions/*", &["DELETE"]),
    ("me/tokens", &["GET", "POST"]),
    ("me/tokens/*", &["DELETE"]),
    ("moderation/decisions/*/appeal", &["POST"]),
    ("moderation/projects/*/decisions", &["GET"]),
    ("moderation/versions/*/decisions", &["GET"]),
    ("organizations", &["POST"]),
    ("organizations/*", &["GET", "PATCH", "DELETE"]),
    ("organizations/*/members", &["PUT"]),
    ("organizations/*/members/*", &["DELETE"]),
    ("organizations/*/members/accept", &["POST"]),
    ("organizations/*/projects/*", &["PUT", "DELETE"]),
    ("organizations/*/uploads", &["POST"]),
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
    ("tags", &["GET"]),
    ("uploads/*/complete", &["POST"]),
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

/// The session that an answer sets, which is empty where it ends.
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
        let session = self.secrets.get(SESSION);
        let with = |request: reqwest::RequestBuilder| match &session {
            Some(session) => request.header("cookie", format!("{COOKIE}={session}")),
            None => request,
        };
        let mut url =
            Url::parse(&self.url(&format!("/v1/{path}"))).map_err(|e| Error::Said(e.to_string()))?;
        url.set_query((!query.is_empty()).then_some(&query));
        // To complete an upload the site reads the whole file.
        let patience = Duration::from_secs(if path.ends_with("/complete") { 300 } else { 30 });
        let method = Method::from_bytes(method.as_bytes()).map_err(|e| Error::Said(e.to_string()))?;
        let mut request = with(self.client.request(method.clone(), url)).timeout(patience);
        if method != Method::GET {
            // An answer without a proof, as to nobody, makes the site refuse what follows.
            let me = with(self.client.get(self.url("/v1/me"))).timeout(Duration::from_secs(30));
            let me: Value = me.send().await?.json().await.unwrap_or_default();
            request = request.header("x-csrf-token", me["csrf_token"].as_str().unwrap_or_default());
        }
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
        // Not known until `me`, and the one before could be somebody else.
        self.secrets.forget(ACCOUNT);
        self.secrets.set(TOKEN, &given.token);
        if let Some(session) = session {
            self.secrets.set(SESSION, &session);
        }
        match self.me().await? {
            Some(me) => Ok(me),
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

    /// The offline name of who is signed in, signed for a while. ModKitsu chooses it, so none is asked for.
    pub(crate) async fn offline_lease(&self, nonce: &str) -> Result<Lease> {
        let request = self
            .client
            .post(self.url("/v1/me/offline-lease"))
            .json(&json!({"nonce": nonce}));
        Ok(self.send(request).await?.json().await?)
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
