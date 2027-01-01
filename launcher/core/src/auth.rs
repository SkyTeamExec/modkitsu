//! Signing in with Microsoft, and whether the account owns Minecraft: Java Edition. Playing without a
//! token of theirs is in `offline`.

use std::{
    collections::HashMap,
    fs,
    path::{Path, PathBuf},
};

use base64::Engine;
use reqwest::{Client, StatusCode};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use tokio::sync::Mutex;

use crate::{Error, Result, loopback::Loopback, now, said, secrets::Secrets};

const SCOPE: &str = "XboxLive.signin offline_access";

/// Where the servers are; tests have their own.
#[derive(Clone, Debug)]
pub struct Servers {
    pub microsoft: String,
    pub xbox: String,
    pub xsts: String,
    pub minecraft: String,
    pub profile: String,
    /// Where Mojang looks up names, and what somebody of that name wears.
    pub names: String,
    pub sessions: String,
}

impl Default for Servers {
    fn default() -> Self {
        Self {
            microsoft: "https://login.microsoftonline.com/consumers/oauth2/v2.0".into(),
            xbox: "https://user.auth.xboxlive.com/user/authenticate".into(),
            xsts: "https://xsts.auth.xboxlive.com/xsts/authorize".into(),
            minecraft: "https://api.minecraftservices.com".into(),
            profile: "https://profile.xboxlive.com".into(),
            names: "https://api.mojang.com".into(),
            sessions: "https://sessionserver.mojang.com".into(),
        }
    }
}

/// An account that was seen to own the game. Its tokens are elsewhere.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Account {
    /// Mojang's, without dashes.
    pub uuid: String,
    pub name: String,
    #[serde(default)]
    pub skin: String,
    /// Whether that skin has the thin arms.
    #[serde(default)]
    pub slim: bool,
    /// The picture of the Xbox profile, empty if there is none to see.
    #[serde(default)]
    pub picture: String,
    /// Those that Mojang gave it.
    #[serde(default)]
    pub capes: Vec<Cape>,
    /// When its licence was last seen.
    pub checked: u64,
}

/// What a player wears.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct Worn {
    pub name: String,
    pub slim: bool,
    /// Of the picture.
    pub url: String,
}

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Cape {
    pub id: String,
    pub name: String,
    pub url: String,
    pub active: bool,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Accounts {
    pub active: Option<String>,
    pub all: Vec<Account>,
}

/// A friend of one of the Microsoft accounts.
#[derive(Clone, Debug, Serialize)]
pub struct GameFriend {
    pub uuid: String,
    pub name: String,
    /// The name of the account that knows them.
    pub via: String,
}

/// Who plays online. Only made here, for an account that owns the game.
#[derive(Clone, Debug)]
pub struct Player {
    pub account: Account,
    pub(crate) token: String,
    /// Without a connection, with a licence that was seen on this computer before.
    pub unchecked: bool,
}

#[derive(Deserialize)]
struct Tokens {
    access_token: String,
    refresh_token: Option<String>,
}

#[derive(Deserialize)]
#[serde(rename_all = "PascalCase")]
struct Xbox {
    token: String,
    display_claims: Claims,
}
#[derive(Deserialize)]
struct Claims {
    xui: Vec<HashMap<String, String>>,
}

#[derive(Deserialize)]
struct Minecraft {
    access_token: String,
    expires_in: u64,
}

#[derive(Debug, Deserialize)]
struct Profile {
    id: String,
    name: String,
    #[serde(default)]
    skins: Vec<Skin>,
    #[serde(default)]
    capes: Vec<GivenCape>,
}
#[derive(Debug, Deserialize)]
struct Skin {
    state: String,
    url: String,
    #[serde(default)]
    variant: String,
}
#[derive(Debug, Deserialize)]
struct GivenCape {
    id: String,
    state: String,
    url: String,
    #[serde(default)]
    alias: String,
}

impl Profile {
    fn account(self) -> Account {
        // Mojang still writes http.
        let safe = |url: String| url.replacen("http://", "https://", 1);
        let skin = self.skins.into_iter().find(|s| s.state == "ACTIVE");
        let slim = skin.as_ref().is_some_and(|s| s.variant == "SLIM");
        Account {
            uuid: self.id,
            name: self.name,
            skin: safe(skin.map(|s| s.url).unwrap_or_default()),
            slim,
            picture: String::new(),
            capes: self
                .capes
                .into_iter()
                .map(|c| Cape {
                    active: c.state == "ACTIVE",
                    name: if c.alias.is_empty() {
                        "Cape".into()
                    } else {
                        c.alias
                    },
                    url: safe(c.url),
                    id: c.id,
                })
                .collect(),
            checked: now(),
        }
    }
}

pub struct Auth {
    client: Client,
    client_id: String,
    servers: Servers,
    file: PathBuf,
    secrets: Secrets,
    /// Mojang's tokens last a day and are too long for some stores, so they are only here.
    fresh: Mutex<HashMap<String, (String, u64)>>,
}

impl Auth {
    /// `client_id` is what Microsoft calls this launcher. It is no secret.
    pub fn new(client: Client, client_id: &str, servers: Servers, dir: &Path, secrets: Secrets) -> Self {
        Self {
            client,
            client_id: client_id.into(),
            servers,
            file: dir.join("accounts.json"),
            secrets,
            fresh: Mutex::default(),
        }
    }

    pub fn ready(&self) -> bool {
        !self.client_id.is_empty()
    }

    pub fn accounts(&self) -> Accounts {
        let json = fs::read(&self.file).ok();
        let mut accounts: Accounts = json
            .and_then(|json| serde_json::from_slice(&json).ok())
            .unwrap_or_default();
        // Builds before 0.8 was out kept one to play offline here, which owns nothing. Its UUID is of version 3.
        let offline = |uuid: &str| uuid.as_bytes().get(12) == Some(&b'3');
        accounts.all.retain(|a| !offline(&a.uuid));
        accounts.active = accounts.active.filter(|uuid| !offline(uuid));
        accounts
    }

    fn save(&self, accounts: &Accounts) -> Result<()> {
        Ok(crate::write(&self.file, &serde_json::to_vec_pretty(accounts)?)?)
    }

    /// Which account is active. None is the one of ModKitsu, which does not own the game.
    pub fn choose(&self, uuid: Option<String>) -> Result<()> {
        let mut accounts = self.accounts();
        if uuid.is_none() || accounts.all.iter().any(|a| Some(&a.uuid) == uuid.as_ref()) {
            accounts.active = uuid;
            self.save(&accounts)?;
        }
        Ok(())
    }

    pub async fn forget(&self, uuid: &str) -> Result<()> {
        let mut accounts = self.accounts();
        accounts.all.retain(|a| a.uuid != uuid);
        if accounts.active.as_deref() == Some(uuid) {
            accounts.active = accounts.all.first().map(|a| a.uuid.clone());
        }
        self.secrets.forget(uuid);
        self.fresh.lock().await.remove(uuid);
        self.save(&accounts)
    }

    /// Whether an account here was seen to own the game, which playing offline needs too.
    pub fn owned(&self) -> bool {
        !self.accounts().all.is_empty()
    }

    /// Signs in with the browser. `open` shows it the address.
    pub async fn sign_in(&self, open: impl FnOnce(&str) -> Result<()>) -> Result<Account> {
        if !self.ready() {
            return said(
                "This build of the launcher is not registered with Microsoft yet, so nobody can sign in.",
            );
        }
        let back = Loopback::new().await?;
        let redirect = format!("http://localhost:{}", back.port);
        let address = reqwest::Url::parse_with_params(
            &format!("{}/authorize", self.servers.microsoft),
            [
                ("client_id", self.client_id.as_str()),
                ("response_type", "code"),
                ("redirect_uri", &redirect),
                ("scope", SCOPE),
                ("state", &back.state),
                ("code_challenge", &back.challenge()),
                ("code_challenge_method", "S256"),
                ("prompt", "select_account"),
            ],
        );
        open(address.map_err(|e| Error::Said(e.to_string()))?.as_str())?;
        let code = back.code().await?;
        let tokens = self
            .tokens(&[
                ("grant_type", "authorization_code"),
                ("code", &code),
                ("redirect_uri", &redirect),
                ("code_verifier", &back.verifier),
            ])
            .await?;
        self.check(tokens).await.map(|(account, _)| account)
    }

    async fn tokens(&self, form: &[(&str, &str)]) -> Result<Tokens> {
        let url = format!("{}/token", self.servers.microsoft);
        let common = [("client_id", self.client_id.as_str()), ("scope", SCOPE)];
        let form: Vec<_> = form.iter().copied().chain(common).collect();
        let answer = self.client.post(url).form(&form).send().await?;
        if answer.status() == StatusCode::BAD_REQUEST {
            return said("Microsoft no longer accepts this sign-in. Sign in again.");
        }
        Ok(answer.error_for_status()?.json().await?)
    }

    /// Goes from Microsoft over Xbox to Mojang, and only keeps an account that owns the game.
    async fn check(&self, tokens: Tokens) -> Result<(Account, String)> {
        let post = |url: &str, body: Value| self.client.post(url).json(&body).send();
        let xbox: Xbox = post(
            &self.servers.xbox,
            json!({"Properties": {"AuthMethod": "RPS", "SiteName": "user.auth.xboxlive.com",
                "RpsTicket": format!("d={}", tokens.access_token)},
                "RelyingParty": "http://auth.xboxlive.com", "TokenType": "JWT"}),
        )
        .await?
        .error_for_status()?
        .json()
        .await?;
        let answer = post(
            &self.servers.xsts,
            json!({"Properties": {"SandboxId": "RETAIL", "UserTokens": [&xbox.token]},
                "RelyingParty": "rp://api.minecraftservices.com/", "TokenType": "JWT"}),
        )
        .await?;
        if answer.status() == StatusCode::UNAUTHORIZED {
            let problem: Value = answer.json().await.unwrap_or_default();
            return said(match problem["XErr"].as_u64() {
                Some(2148916233) => {
                    "This Microsoft account has no Xbox profile yet. Make one at xbox.com, then sign in again."
                }
                Some(2148916235) => "Xbox is not available in the country of this account.",
                Some(2148916236 | 2148916237) => "Xbox asks this account to confirm its age at xbox.com.",
                Some(2148916238) => {
                    "This is a child's account. An adult has to add it to a Microsoft family first."
                }
                _ => "Xbox does not accept this account.",
            });
        }
        let xsts: Xbox = answer.error_for_status()?.json().await?;
        let Some(user) = xsts.display_claims.xui.first().and_then(|u| u.get("uhs")) else {
            return said("Xbox gave an answer that cannot be read.");
        };
        let url = format!("{}/authentication/login_with_xbox", self.servers.minecraft);
        let answer = post(
            &url,
            json!({"identityToken": format!("XBL3.0 x={user};{}", xsts.token)}),
        )
        .await?;
        if answer.status() == StatusCode::FORBIDDEN {
            return said("Mojang has not allowed this launcher to sign people in yet.");
        }
        let minecraft: Minecraft = answer.error_for_status()?.json().await?;
        let mut account = self.profile(&minecraft.access_token).await?.account();
        account.picture = self.gamerpic(&xbox.token).await.unwrap_or_default();
        if let Some(refresh) = tokens.refresh_token {
            self.secrets.set(&account.uuid, &refresh);
        }
        let until = now() + minecraft.expires_in;
        self.fresh
            .lock()
            .await
            .insert(account.uuid.clone(), (minecraft.access_token.clone(), until));
        self.keep(&account)?;
        Ok((account, minecraft.access_token))
    }

    /// Only for show, so whatever goes wrong here does not stop anybody from signing in.
    async fn gamerpic(&self, user: &str) -> Option<String> {
        let answer = self
            .client
            .post(&self.servers.xsts)
            .json(
                &json!({"Properties": {"SandboxId": "RETAIL", "UserTokens": [user]},
                "RelyingParty": "http://xboxlive.com", "TokenType": "JWT"}),
            )
            .send()
            .await
            .ok()?;
        let xsts: Xbox = answer.error_for_status().ok()?.json().await.ok()?;
        let hash = xsts.display_claims.xui.first()?.get("uhs")?;
        let url = format!(
            "{}/users/me/profile/settings?settings=GameDisplayPicRaw",
            self.servers.profile
        );
        let answer = self
            .client
            .get(url)
            .header("authorization", format!("XBL3.0 x={hash};{}", xsts.token))
            .header("x-xbl-contract-version", "2")
            .send()
            .await
            .ok()?;
        let found: Value = answer.error_for_status().ok()?.json().await.ok()?;
        let picture = found["profileUsers"][0]["settings"][0]["value"].as_str()?;
        Some(picture.replacen("http://", "https://", 1))
    }

    fn keep(&self, account: &Account) -> Result<()> {
        let mut accounts = self.accounts();
        match accounts.all.iter_mut().find(|a| a.uuid == account.uuid) {
            Some(known) => {
                // Changing a skin or cape does not ask Xbox again.
                let picture = std::mem::take(&mut known.picture);
                known.clone_from(account);
                if known.picture.is_empty() {
                    known.picture = picture;
                }
            }
            None => {
                accounts.active = Some(account.uuid.clone());
                accounts.all.push(account.clone());
            }
        }
        self.save(&accounts)
    }

    /// Only who owns the game has a profile, those with Game Pass included.
    async fn profile(&self, token: &str) -> Result<Profile> {
        let url = |path: &str| format!("{}{path}", self.servers.minecraft);
        let answer = self
            .client
            .get(url("/minecraft/profile"))
            .bearer_auth(token)
            .send()
            .await?;
        if answer.status() != StatusCode::NOT_FOUND {
            return Ok(answer.error_for_status()?.json().await?);
        }
        let answer = self
            .client
            .get(url("/entitlements/mcstore"))
            .bearer_auth(token)
            .send()
            .await?;
        let owned: Value = answer.error_for_status()?.json().await?;
        let java = |item: &Value| {
            matches!(
                item["name"].as_str(),
                Some("game_minecraft" | "product_minecraft")
            )
        };
        if owned["items"]
            .as_array()
            .is_some_and(|items| items.iter().any(java))
        {
            return said(
                "This account owns Minecraft but has no name yet. Choose one at minecraft.net, then sign in again.",
            );
        }
        said("This Microsoft account does not own Minecraft: Java Edition.")
    }

    /// The account that plays now. Its licence is looked at again whenever there is a connection.
    pub async fn player(&self) -> Result<Player> {
        let accounts = self.accounts();
        let active = accounts
            .all
            .iter()
            .find(|a| Some(&a.uuid) == accounts.active.as_ref());
        let Some(account) = active.cloned() else {
            return said("Sign in with the Microsoft account that owns Minecraft: Java Edition.");
        };
        self.play_as(account).await
    }

    /// Those added in the game, by every Microsoft account here, each once. Only reads: Mojang says
    /// nothing officially about these addresses, so nothing is changed through them.
    pub async fn friends(&self) -> Result<Vec<GameFriend>> {
        #[derive(Deserialize)]
        struct Named {
            #[serde(rename = "profileId")]
            uuid: String,
            name: String,
        }
        #[derive(Deserialize)]
        struct List {
            friends: Vec<Named>,
        }
        let mut all: Vec<GameFriend> = Vec::new();
        let (mut answered, mut problem) = (false, None);
        for account in self.accounts().all {
            let via = account.name.clone();
            let read = async {
                let player = self.play_as(account).await?;
                if player.unchecked {
                    return said("Friends of Minecraft need a connection.");
                }
                let url = format!("{}/friends", self.servers.minecraft);
                let request = self.client.get(url).bearer_auth(&player.token);
                let answer = request.send().await?.error_for_status()?;
                Ok(answer.json::<List>().await?)
            };
            match read.await {
                Ok(list) => {
                    answered = true;
                    for friend in list.friends {
                        if !all.iter().any(|known| known.uuid == friend.uuid) {
                            all.push(GameFriend {
                                uuid: friend.uuid,
                                name: friend.name,
                                via: via.clone(),
                            });
                        }
                    }
                }
                Err(e) => problem = Some(e),
            }
        }
        match problem {
            Some(problem) if !answered => Err(problem),
            _ => {
                all.sort_by_key(|f| f.name.to_lowercase());
                Ok(all)
            }
        }
    }

    async fn play_as(&self, account: Account) -> Result<Player> {
        let fresh = self.fresh.lock().await.get(&account.uuid).cloned();
        if let Some((token, until)) = fresh {
            // Long enough to start the game.
            if until > now() + 600 {
                return Ok(Player {
                    account,
                    token,
                    unchecked: false,
                });
            }
        }
        let Some(refresh) = self.secrets.get(&account.uuid) else {
            return said("Sign in with Microsoft again: this computer did not keep it.");
        };
        let renewed = async {
            let tokens = self
                .tokens(&[("grant_type", "refresh_token"), ("refresh_token", &refresh)])
                .await?;
            self.check(tokens).await
        };
        match renewed.await {
            Ok((account, token)) => Ok(Player {
                account,
                token,
                unchecked: false,
            }),
            Err(Error::Http(e)) if e.is_connect() || e.is_timeout() => Ok(Player {
                account,
                token: "0".into(),
                unchecked: true,
            }),
            Err(problem) => Err(problem),
        }
    }

    /// The skin that a player of Java Edition wears, from Mojang. Nobody needs to be signed in for it.
    pub async fn player_skin(&self, name: &str) -> Result<Worn> {
        const UNKNOWN: &str = "No player of Java Edition has that name.";
        // It becomes part of an address.
        let plain = |c: char| c.is_ascii_alphanumeric() || c == '_';
        if name.is_empty() || name.len() > 16 || !name.chars().all(plain) {
            return said(UNKNOWN);
        }
        let url = format!("{}/users/profiles/minecraft/{name}", self.servers.names);
        let answer = self.client.get(url).send().await?;
        if matches!(answer.status(), StatusCode::NOT_FOUND | StatusCode::NO_CONTENT) {
            return said(UNKNOWN);
        }
        let who: Value = answer.error_for_status()?.json().await?;
        let (Some(id), Some(name)) = (who["id"].as_str(), who["name"].as_str()) else {
            return said(UNKNOWN);
        };
        if id.len() != 32 || !id.chars().all(|c| c.is_ascii_hexdigit()) {
            return said(UNKNOWN);
        }
        let url = format!("{}/session/minecraft/profile/{id}", self.servers.sessions);
        let profile: Value = self
            .client
            .get(url)
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        let textures = profile["properties"]
            .as_array()
            .and_then(|all| all.iter().find(|p| p["name"] == "textures"))
            .and_then(|p| p["value"].as_str())
            .and_then(|value| base64::engine::general_purpose::STANDARD.decode(value).ok())
            .and_then(|json| serde_json::from_slice::<Value>(&json).ok());
        let skin = textures.as_ref().map(|t| &t["textures"]["SKIN"]);
        let url = skin
            .and_then(|s| s["url"].as_str())
            .map(|url| url.replacen("http://", "https://", 1));
        let Some(url) = url else {
            return said(format!("{name} wears a default skin."));
        };
        Ok(Worn {
            name: name.into(),
            slim: skin.is_some_and(|s| s["metadata"]["model"] == "slim"),
            url,
        })
    }

    /// Wears one of the account's capes in the game, everywhere, or none.
    pub async fn wear_cape(&self, id: Option<&str>) -> Result<Account> {
        let player = self.player().await?;
        if player.unchecked {
            return said("Changing the cape needs a connection.");
        }
        let url = format!("{}/minecraft/profile/capes/active", self.servers.minecraft);
        let request = match id {
            Some(id) => self.client.put(url).json(&json!({"capeId": id})),
            None => self.client.delete(url),
        };
        let answer = request.bearer_auth(&player.token).send().await?;
        let account = answer.error_for_status()?.json::<Profile>().await?.account();
        self.keep(&account)?;
        Ok(account)
    }

    /// Wears a skin in the game, everywhere.
    pub async fn wear(&self, png: Vec<u8>, slim: bool) -> Result<Account> {
        let player = self.player().await?;
        if player.unchecked {
            return said("Changing the skin needs a connection.");
        }
        let picture = reqwest::multipart::Part::bytes(png)
            .file_name("skin.png")
            .mime_str("image/png")?;
        let form = reqwest::multipart::Form::new()
            .text("variant", if slim { "slim" } else { "classic" })
            .part("file", picture);
        let url = format!("{}/minecraft/profile/skins", self.servers.minecraft);
        let answer = self
            .client
            .post(url)
            .bearer_auth(&player.token)
            .multipart(form)
            .send()
            .await?;
        let account = answer.error_for_status()?.json::<Profile>().await?.account();
        self.keep(&account)?;
        Ok(account)
    }
}
