//! What the launcher is doing, for all commands.

use std::{
    collections::HashMap,
    path::PathBuf,
    sync::{Arc, Mutex, MutexGuard, PoisonError, atomic::Ordering::Relaxed},
};

use modkitsu_core::{
    auth::{Auth, Servers},
    content::Sites,
    download::Progress,
    instance::{Installer, Instances},
    launch::{AuthMode, LaunchAuth},
    modkitsu::ModKitsu,
    offline::{KEY, Offline},
    secrets::Secrets,
    settings::Settings,
};
use serde::Serialize;
use tokio::sync::{Notify, watch};

/// What Microsoft calls this launcher. No secret, but it has to be registered: see launcher/README.md.
const CLIENT_ID: Option<&str> = option_env!("MODKITSU_MS_CLIENT_ID");

/// What went wrong, in words for the person.
#[derive(Debug, Serialize)]
pub struct Problem(pub String);

impl<E: std::fmt::Display> From<E> for Problem {
    fn from(cause: E) -> Self {
        Self(cause.to_string())
    }
}

pub type Answer<T> = Result<T, Problem>;

/// A panic elsewhere does not make the rest of the launcher useless.
pub fn lock<T>(of: &Mutex<T>) -> MutexGuard<'_, T> {
    of.lock().unwrap_or_else(PoisonError::into_inner)
}

struct Now {
    title: String,
    instance: Option<String>,
    progress: Arc<Progress>,
    stop: Arc<Notify>,
}

#[derive(Serialize)]
pub struct Job {
    title: String,
    instance: Option<String>,
    stage: String,
    done: u64,
    total: u64,
}

pub struct Game {
    pub started: u64,
    pub stop: Arc<Notify>,
    /// The world of this game that friends can come into.
    pub hosted: Option<Hosted>,
}

pub struct Hosted {
    pub code: String,
    pub task: tauri::async_runtime::JoinHandle<()>,
}

impl Drop for Hosted {
    fn drop(&mut self) {
        self.task.abort();
    }
}

/// A game that ended by itself and not well.
#[derive(Clone, Serialize)]
pub struct Crash {
    pub instance: String,
    pub name: String,
    pub words: Option<String>,
}

pub struct Launcher {
    pub dir: PathBuf,
    pub client: reqwest::Client,
    pub settings: Mutex<Settings>,
    pub sites: Sites,
    pub instances: Instances,
    pub auth: Auth,
    pub modkitsu: ModKitsu,
    pub offline: Offline,
    pub games: Mutex<HashMap<String, Game>>,
    pub crash: Mutex<Option<Crash>>,
    /// A `modkitsu://` link that nobody has looked at yet.
    pub link: Mutex<Option<String>>,
    /// Which console is read: a page counts its wishes, and only the last one goes on.
    pub console: watch::Sender<u64>,
    /// The same for the news of changes.
    pub live: watch::Sender<u64>,
    /// What the page wants to hear of there.
    pub asks: watch::Sender<String>,
    /// Two jobs could write the same file, so they wait for each other.
    turn: tokio::sync::Mutex<()>,
    now: Mutex<Option<Now>>,
}

impl Launcher {
    pub fn new(dir: PathBuf, settings: Settings) -> reqwest::Result<Self> {
        let agent = concat!("ModKitsu-Launcher/", env!("CARGO_PKG_VERSION"));
        let builder = || {
            reqwest::Client::builder()
                .user_agent(agent)
                .connect_timeout(std::time::Duration::from_secs(15))
        };
        let client = builder()
            .read_timeout(std::time::Duration::from_secs(30))
            .build()?;
        let sites = Sites::new(client.clone());
        Ok(Self {
            auth: Auth::new(
                client.clone(),
                CLIENT_ID.unwrap_or_default(),
                Servers::default(),
                &dir,
                Secrets::default(),
            ),
            modkitsu: ModKitsu {
                // It may be silent for long while the site reads a file; each question has its own limit.
                client: builder().build()?,
                site: sites.modkitsu.clone(),
                secrets: Secrets::default(),
            },
            offline: Offline::new(&dir, KEY),
            instances: Instances::new(&dir),
            settings: Mutex::new(settings),
            sites,
            client,
            dir,
            games: Mutex::default(),
            crash: Mutex::default(),
            link: Mutex::default(),
            console: watch::Sender::default(),
            live: watch::Sender::default(),
            asks: watch::Sender::default(),
            turn: tokio::sync::Mutex::default(),
            now: Mutex::default(),
        })
    }

    pub fn installer<'a>(&'a self, progress: &'a Progress) -> Installer<'a> {
        Installer {
            client: &self.client,
            dir: &self.dir,
            instances: &self.instances,
            progress,
        }
    }

    /// Does `work` once it is its turn. It tells `progress`, and ends early when somebody stops it.
    pub async fn job<T>(
        &self,
        title: String,
        instance: Option<&str>,
        progress: &Arc<Progress>,
        work: impl Future<Output = Answer<T>> + Send,
    ) -> Answer<T> {
        let _turn = self.turn.lock().await;
        let stop = Arc::new(Notify::new());
        *lock(&self.now) = Some(Now {
            title,
            instance: instance.map(Into::into),
            progress: progress.clone(),
            stop: stop.clone(),
        });
        let done = tokio::select! {
            done = work => done,
            () = stop.notified() => Err(Problem("Stopped.".into())),
        };
        *lock(&self.now) = None;
        done
    }

    pub fn stop(&self) {
        if let Some(now) = &*lock(&self.now) {
            now.stop.notify_one();
        }
    }

    pub fn doing(&self) -> Option<Job> {
        lock(&self.now).as_ref().map(|now| Job {
            title: now.title.clone(),
            instance: now.instance.clone(),
            stage: now.progress.stage(),
            done: now.progress.done.load(Relaxed),
            total: now.progress.total.load(Relaxed),
        })
    }

    /// On whose word the game is started. Nothing starts without one.
    pub async fn who(&self, mode: AuthMode) -> Answer<LaunchAuth> {
        Ok(match mode {
            AuthMode::Microsoft => LaunchAuth::Microsoft(self.auth.player().await?),
            AuthMode::Offline => {
                let bound = self.offline.player(&self.auth, &self.modkitsu)?;
                LaunchAuth::ModKitsuOfflineBound(Box::new(bound))
            }
            AuthMode::Demo if cfg!(feature = "demo") => LaunchAuth::Demo,
            AuthMode::Demo => {
                return Err(Problem(
                    "This build of the launcher does not start the demo.".into(),
                ));
            }
        })
    }

    pub fn idle(&self, id: &str) -> Answer<()> {
        if lock(&self.games).contains_key(id) {
            return Err(Problem("Close the game first.".into()));
        }
        Ok(())
    }
}
