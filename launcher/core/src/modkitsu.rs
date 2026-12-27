//! The account on ModKitsu, which is not the one of the game.

use reqwest::{Client, StatusCode, Url};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

use crate::{Error, Result, loopback::Loopback, said, secrets::Secrets};

const TOKEN: &str = "modkitsu";
/// The cookie of somebody signed in to the site.
pub const SESSION: &str = "__Host-session";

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
    pub active: bool,
    /// The address of its PNG on the site.
    pub url: String,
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
        let answer = request.bearer_auth(self.token()?).send().await?;
        if answer.status() == StatusCode::UNAUTHORIZED {
            self.secrets.forget(TOKEN);
            return said("ModKitsu no longer knows this launcher. Sign in again.");
        }
        if answer.status().is_client_error() {
            let problem: Value = answer.json().await.unwrap_or_default();
            return said(format!(
                "ModKitsu refused: {}.",
                problem["detail"].as_str().unwrap_or("no reason given")
            ));
        }
        Ok(answer.error_for_status()?)
    }

    /// Signs in with the browser, where somebody signed in to the site allows it. Also gives the session
    /// for the pages of the site.
    pub async fn sign_in(&self, open: impl FnOnce(&str) -> Result<()>) -> Result<(Me, Option<String>)> {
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
        let session = answer.headers().get_all("set-cookie").iter().find_map(|c| {
            let (name, rest) = c.to_str().ok()?.split_once('=')?;
            (name == SESSION).then(|| rest.split(';').next().unwrap_or_default().to_owned())
        });
        let given: Given = answer.error_for_status()?.json().await?;
        self.secrets.set(TOKEN, &given.token);
        match self.me().await? {
            Some(me) => Ok((me, session)),
            None => said("ModKitsu did not accept the sign-in. Try again."),
        }
    }

    /// Who is signed in, if anybody.
    pub async fn me(&self) -> Result<Option<Me>> {
        if self.secrets.get(TOKEN).is_none() {
            return Ok(None);
        }
        match self.send(self.client.get(self.url("/v1/me"))).await {
            Ok(answer) => {
                let mut me: Me = answer.json().await?;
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
    pub async fn sign_out(&self, session: Option<String>) -> Result<()> {
        let mut end = self.client.delete(self.url("/v1/auth/launcher/token"));
        if let Some(session) = session {
            end = end.json(&json!({"session": session}));
        }
        let ended = self.send(end).await;
        self.secrets.forget(TOKEN);
        match ended {
            Err(Error::Http(_)) => said(
                "You are signed out here, but ModKitsu could not be told. End it on the site under Settings, API tokens.",
            ),
            _ => Ok(()),
        }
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

    pub async fn add_skin(&self, name: &str, slim: bool, png: Vec<u8>) -> Result<()> {
        let request = self
            .client
            .post(self.url("/v1/me/skins"))
            .query(&[("name", name), ("slim", if slim { "true" } else { "false" })]);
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
