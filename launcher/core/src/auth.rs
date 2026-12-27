//! Signing in with Microsoft, and whether the account owns Minecraft: Java Edition. Next to such an
//! account, one to play without Microsoft, whose name and UUID ModKitsu gives out.

use std::{
    collections::HashMap,
    fs,
    path::{Path, PathBuf},
};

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
}

impl Default for Servers {
    fn default() -> Self {
        Self {
            microsoft: "https://login.microsoftonline.com/consumers/oauth2/v2.0".into(),
            xbox: "https://user.auth.xboxlive.com/user/authenticate".into(),
            xsts: "https://xsts.auth.xboxlive.com/xsts/authorize".into(),
            minecraft: "https://api.minecraftservices.com".into(),
        }
    }
}

/// Who vouches for an account. The two never share a UUID: Mojang's are of version 4, offline ones
/// of version 3, and only those of Microsoft ever get a token.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Kind {
    /// Seen to own the game. Accounts kept before there was another kind are these.
    #[default]
    Microsoft,
    /// For playing alone, on a LAN or on servers that ask nobody. Only next to a Microsoft account.
    Offline,
}

/// An account that was seen to own the game, or one to play offline with. Tokens are elsewhere.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Account {
    /// Mojang's, or for an offline one ModKitsu's; without dashes.
    pub uuid: String,
    pub name: String,
    #[serde(default)]
    pub skin: String,
    /// When its licence was last seen, or when it was made for an offline one.
    pub checked: u64,
    #[serde(default)]
    pub kind: Kind,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Accounts {
    pub active: Option<String>,
    pub all: Vec<Account>,
}

/// Who plays. Only made here, while an account on this computer owns the game.
#[derive(Clone, Debug)]
pub struct Player {
    pub account: Account,
    pub(crate) token: String,
    /// A Microsoft account without a connection, with a licence that was seen on this computer before.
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
}
#[derive(Debug, Deserialize)]
struct Skin {
    state: String,
    url: String,
}

impl Profile {
    fn account(self) -> Account {
        let skin = self
            .skins
            .into_iter()
            .find(|s| s.state == "ACTIVE")
            .map(|s| s.url);
        // Mojang still writes http.
        let skin = skin.unwrap_or_default().replacen("http://", "https://", 1);
        Account {
            uuid: self.id,
            name: self.name,
            skin,
            checked: now(),
            kind: Kind::Microsoft,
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
        json.and_then(|json| serde_json::from_slice(&json).ok())
            .unwrap_or_default()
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

    /// Whether a Microsoft account here was seen to own the game, which playing offline needs.
    pub fn owned(&self) -> bool {
        self.accounts().all.iter().any(|a| a.kind == Kind::Microsoft)
    }

    /// Keeps the offline account that ModKitsu gave out and plays with it. There is one: another
    /// name is another player, so it takes the place of the one before.
    pub fn add_offline(&self, name: &str, uuid: &str) -> Result<Account> {
        if !self.owned() {
            return said("Add a Microsoft account that owns Minecraft: Java Edition first.");
        }
        let uuid = uuid.replace('-', "").to_ascii_lowercase();
        // Only what the game itself makes of a name, so that it cannot pass for a Microsoft account.
        let plain = |b: u8| b.is_ascii_alphanumeric() || b == b'_';
        if uuid.len() != 32 || !uuid.bytes().all(|b| b.is_ascii_hexdigit()) || uuid.as_bytes()[12] != b'3' {
            return said("ModKitsu gave an offline player that cannot be used.");
        }
        if !(3..=16).contains(&name.len()) || !name.bytes().all(plain) {
            return said("ModKitsu gave an offline player that cannot be used.");
        }
        let account = Account {
            uuid,
            name: name.into(),
            skin: String::new(),
            checked: now(),
            kind: Kind::Offline,
        };
        let mut accounts = self.accounts();
        accounts.all.retain(|a| a.kind != Kind::Offline);
        accounts.active = Some(account.uuid.clone());
        accounts.all.push(account.clone());
        self.save(&accounts)?;
        Ok(account)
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
            json!({"Properties": {"SandboxId": "RETAIL", "UserTokens": [xbox.token]},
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
        let account = self.profile(&minecraft.access_token).await?.account();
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

    fn keep(&self, account: &Account) -> Result<()> {
        let mut accounts = self.accounts();
        match accounts.all.iter_mut().find(|a| a.uuid == account.uuid) {
            Some(known) => known.clone_from(account),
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
        if account.kind == Kind::Offline {
            // No token of Microsoft ever goes with it: the game is told it plays offline.
            if !accounts.all.iter().any(|a| a.kind == Kind::Microsoft) {
                return said(
                    "Playing offline needs a Microsoft account that owns Minecraft: Java Edition here too.",
                );
            }
            return Ok(Player {
                account,
                token: "0".into(),
                unchecked: false,
            });
        }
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

    /// Wears a skin in the game, everywhere.
    pub async fn wear(&self, png: Vec<u8>, slim: bool) -> Result<Account> {
        let player = self.player().await?;
        if player.account.kind == Kind::Offline {
            return said("Only Microsoft accounts wear a skin in the game everywhere.");
        }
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
