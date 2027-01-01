//! Everything the page can ask for. Each command also has to be named in build.rs and in
//! capabilities/main.json.

use std::{
    collections::{HashMap, HashSet},
    fs,
    io::Write,
    path::{Path, PathBuf},
    sync::{Arc, atomic::Ordering::Relaxed},
    time::{Duration, SystemTime, UNIX_EPOCH},
};

use modkitsu_core::{
    self as core,
    auth::{Account, Accounts, GameFriend, Worn},
    content::{Found, Kind, Project, Query, Release, Source, Tag, Update},
    download::{self, File, Progress, small},
    instance::{Dropped, Instance, Options, Pack, World, split},
    launch::{AuthMode, Join, Launch, LaunchAuth, Play, explain},
    loader::{self, Build, Loader},
    meta::{Platform, Shared},
    modkitsu::{self, Answered, Asked, Friend, Heard, Lines, Me, Saved, Skin},
    offline::Status as LeaseStatus,
    pack,
    relay::{self, Door},
    server::{Asks, Home, by_hand, strangers},
    settings::Settings,
    versions::{self, Versions},
};
use serde::{Deserialize, Serialize, de::DeserializeOwned};
use tauri::{
    AppHandle, Manager, State, WebviewUrl, WebviewWindow, WebviewWindowBuilder,
    ipc::{Channel, InvokeBody, Request, Response},
};
use tauri_plugin_dialog::DialogExt;
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;
use tokio::sync::{Notify, watch};

use crate::state::{Answer, Crash, Game, Hosted, Job, Launcher, Problem, lock};
use crate::{
    discord,
    local::{self as here},
};

type Of<'a> = State<'a, Launcher>;

pub fn all() -> impl Fn(tauri::ipc::Invoke) -> bool + Send + Sync + 'static {
    tauri::generate_handler![
        about,
        newer,
        renew,
        set_settings,
        status,
        stop_job,
        open_page,
        open_payment,
        open_bedrock,
        versions_of_game,
        builds,
        instances,
        here::pin,
        here::duplicate,
        here::bring,
        here::restore_points,
        here::restore,
        here::bisect,
        here::bisect_start,
        here::bisect_answer,
        here::bisect_stop,
        here::screenshots,
        here::screenshot,
        here::remove_screenshot,
        here::shortcut,
        here::may_play,
        world_open,
        world_code,
        world_close,
        world_join,
        friends,
        befriend,
        invite_friend,
        my_world,
        game_friends,
        unfriend,
        here::share,
        here::unshare,
        here::my_shared,
        here::shared,
        here::adopt,
        instance,
        create,
        change,
        delete,
        move_to,
        install,
        play,
        join_server,
        stop_game,
        switch,
        remove,
        add,
        add_files,
        recognise,
        drop_file,
        drop_pack,
        updates,
        update,
        search,
        project,
        releases,
        brief,
        tags,
        install_pack,
        save_release,
        import,
        export,
        worlds,
        back_up,
        copy_keys,
        logs,
        log,
        open_folder,
        accounts,
        sign_in,
        choose_account,
        refresh_account,
        forget_account,
        get_offline_lease_status,
        sync_offline_identity,
        wear_in_game,
        cape_in_game,
        skin_picture,
        me,
        modkitsu_sign_in,
        modkitsu_sign_out,
        modkitsu_accounts,
        modkitsu_switch,
        ask,
        send_file,
        console,
        live,
        ask_live,
        server_file,
        put_server_file,
        save_server_file,
        skins,
        add_skin,
        player_skin,
        save_skin,
        wear,
        delete_skin
    ]
}

/// The whole question of a page. Tauri itself says nothing of what a command does not know.
fn whole<T: DeserializeOwned>(request: &Request) -> Answer<T> {
    match request.body() {
        InvokeBody::Json(asked) => Ok(serde_json::from_value(asked.clone())?),
        InvokeBody::Raw(_) => no("That cannot be asked like this."),
    }
}

fn no<T>(words: impl Into<String>) -> Answer<T> {
    Err(Problem(words.into()))
}
fn now() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map_or(0, |d| d.as_secs())
}

#[derive(Serialize)]
struct About {
    version: String,
    os: &'static str,
    /// Where ModKitsu is.
    site: String,
    settings: Settings,
    /// Whether this build can tell Discord what is played.
    discord: bool,
}

#[tauri::command]
fn about(app: AppHandle, launcher: Of) -> About {
    About {
        version: app.package_info().version.to_string(),
        os: Platform::here().os,
        site: launcher.modkitsu.site.clone(),
        settings: lock(&launcher.settings).clone(),
        discord: discord::possible(),
    }
}

/// The key that releases are signed with: see launcher/README.md. One that somebody builds for themselves
/// has the one of ModKitsu, so its button installs a release too.
const UPDATE_KEY: &str = match option_env!("MODKITSU_UPDATE_PUBKEY") {
    Some(key) => key,
    None => include_str!("../update.pub").trim_ascii(),
};

#[derive(Serialize)]
struct Newer {
    version: String,
    /// It can replace itself. Otherwise the person downloads it.
    installs: bool,
}

async fn look_for_newer(app: &AppHandle) -> Answer<Option<tauri_plugin_updater::Update>> {
    use tauri_plugin_updater::{Error, UpdaterExt};
    let updater = app.updater_builder().pubkey(UPDATE_KEY).build()?;
    match updater.check().await {
        // Nothing was released yet, or not for this system.
        Err(Error::ReleaseNotFound | Error::TargetNotFound(_) | Error::TargetsNotFound(_)) => Ok(None),
        found => Ok(found?),
    }
}

#[tauri::command]
async fn newer(app: AppHandle) -> Answer<Option<Newer>> {
    Ok(look_for_newer(&app).await?.map(|update| Newer {
        version: update.version,
        installs: !UPDATE_KEY.is_empty() && !update.signature.is_empty(),
    }))
}

/// Replaces the launcher and starts it again. The signature is checked before anything is written.
#[tauri::command]
async fn renew(app: AppHandle, launcher: Of<'_>) -> Answer<()> {
    let progress = Arc::<Progress>::default();
    let work = async {
        // Whoever plays would lose the count of their time, and what a crash says.
        if !lock(&launcher.games).is_empty() {
            return no("Close the game first.");
        }
        let Some(update) = look_for_newer(&app).await? else {
            return no("This is the newest launcher.");
        };
        progress.at("Downloading");
        let got = |bytes: usize, all: Option<u64>| {
            progress.total.store(all.unwrap_or_default(), Relaxed);
            progress.done.fetch_add(bytes as u64, Relaxed);
        };
        // On Windows this ends the launcher, and the installer starts the new one.
        update.download_and_install(got, || ()).await?;
        Ok(())
    };
    launcher
        .job("Updating the launcher".into(), None, &progress, work)
        .await?;
    app.restart()
}

#[tauri::command(async)]
fn set_settings(app: AppHandle, launcher: Of, settings: Settings) -> Answer<()> {
    settings.save(&launcher.dir)?;
    let was = std::mem::replace(&mut *lock(&launcher.settings), settings).appear;
    if was != lock(&launcher.settings).appear {
        tauri::async_runtime::spawn(async move { appear(&app.state(), true).await });
    }
    Ok(())
}

/// Tells friends that the launcher is open and what is played, where that is switched on; with
/// `changed`, also that it just was switched off. Nothing is lost if one of these does not arrive.
async fn appear(launcher: &Launcher, changed: bool) {
    let on = lock(&launcher.settings).appear;
    if !launcher.modkitsu.signed_in() || !(on || changed) {
        return;
    }
    let (playing, code) = {
        let games = lock(&launcher.games);
        let playing = games.keys().next();
        let code = games
            .values()
            .find_map(|g| g.hosted.as_ref())
            .map(|h| h.code.clone());
        (playing.cloned(), code.unwrap_or_default())
    };
    let playing = playing
        .and_then(|id| launcher.instances.get(&id).ok())
        .map(|i| format!("{} — {}", i.name, i.game))
        .unwrap_or_default();
    let now = on.then_some((playing.as_str(), code.as_str()));
    let _ = launcher.modkitsu.appear(now).await;
}

/// Once a minute, for as long as the launcher runs.
pub async fn keep_appearing(app: AppHandle) {
    let mut minute = tokio::time::interval(std::time::Duration::from_secs(60));
    let mut worlds = None;
    loop {
        minute.tick().await;
        appear(&app.state(), false).await;
        announce_worlds(&app, &mut worlds).await;
    }
}

/// Says on the desktop that a friend opened a world. `seen` is None until the first look, so that
/// starting the launcher announces nothing.
async fn announce_worlds(app: &AppHandle, seen: &mut Option<HashSet<String>>) {
    let launcher: Of = app.state();
    if !lock(&launcher.settings).notify || !launcher.modkitsu.signed_in() {
        *seen = None;
        return;
    }
    let Ok(friends) = launcher.modkitsu.friend_list().await else {
        return;
    };
    let first = seen.is_none();
    for friend in modkitsu::opened(seen.get_or_insert_default(), &friends) {
        if first {
            continue;
        }
        let name = match friend.nickname.is_empty() {
            true => launcher.modkitsu.user(&friend.user_id).await.map(|u| u.1),
            false => Ok(friend.nickname.clone()),
        };
        let name = name.unwrap_or_else(|_| "A friend".into());
        let _ = app
            .notification()
            .builder()
            .title(format!("{name} opened a world"))
            .body("Join it from Friends in ModKitsu.")
            .show();
    }
}

/// The code of the world that is open for friends, if one is.
#[tauri::command]
fn my_world(launcher: Of) -> Option<String> {
    let games = lock(&launcher.games);
    let hosted = games.values().filter_map(|g| g.hosted.as_ref());
    let mut open = hosted.filter(|h| !h.task.inner().is_finished());
    open.next().map(|h| h.code.clone())
}

#[tauri::command]
async fn invite_friend(launcher: Of<'_>, id: String, via: Option<String>) -> Answer<()> {
    let Some(code) = my_world(launcher.clone()) else {
        return Err(Problem("Open your world to friends first.".into()));
    };
    let via = via.unwrap_or_default();
    Ok(launcher.modkitsu.invite(&id, &via, &code).await?)
}

#[tauri::command]
async fn friends(launcher: Of<'_>) -> Answer<Vec<Friend>> {
    Ok(launcher.modkitsu.friends().await?)
}

#[tauri::command]
async fn game_friends(launcher: Of<'_>) -> Answer<Vec<GameFriend>> {
    Ok(launcher.auth.friends().await?)
}

#[tauri::command]
async fn befriend(launcher: Of<'_>, name: String, via: Option<String>) -> Answer<()> {
    let via = via.unwrap_or_default();
    Ok(launcher.modkitsu.befriend(&name, &via).await?)
}

#[tauri::command]
async fn unfriend(launcher: Of<'_>, id: String, via: Option<String>) -> Answer<()> {
    let via = via.unwrap_or_default();
    Ok(launcher.modkitsu.unfriend(&id, &via).await?)
}

#[derive(Serialize)]
struct Status {
    job: Option<Job>,
    /// Instances whose game is on, and since when.
    games: Vec<(String, u64)>,
    /// These are told once.
    crash: Option<Crash>,
    link: Option<String>,
}

#[tauri::command]
fn status(launcher: Of) -> Status {
    Status {
        job: launcher.doing(),
        games: lock(&launcher.games)
            .iter()
            .map(|(id, g)| (id.clone(), g.started))
            .collect(),
        crash: lock(&launcher.crash).take(),
        link: lock(&launcher.link).take(),
    }
}

#[tauri::command]
fn stop_job(launcher: Of) {
    launcher.stop();
}

/// Opens the browser, and nothing else: an address could also name a program.
fn browse(app: &AppHandle, url: &str) -> core::Result<()> {
    if !url.starts_with("https://") && !url.starts_with("http://") {
        return core::said("Only pages of the web can be opened.");
    }
    let opened = app.opener().open_url(url, None::<&str>);
    opened.or_else(|cause| core::said(format!("The browser could not be opened: {cause}")))
}

#[tauri::command(async)]
fn open_page(app: AppHandle, url: String) -> Answer<()> {
    Ok(browse(&app, &url)?)
}

/// Only PayPal's own pages start the payment window.
fn paypal(url: &str) -> Option<tauri::Url> {
    let url = tauri::Url::parse(url).ok()?;
    let theirs = matches!(url.host_str(), Some("www.paypal.com" | "www.sandbox.paypal.com"));
    (url.scheme() == "https" && theirs).then_some(url)
}

/// A small window of its own to pay in. It may ask nothing of the launcher, as no capability names
/// it. It closes when PayPal sends back to the site; the page that opened it asks what was paid.
#[tauri::command(async)]
fn open_payment(app: AppHandle, url: String) -> Answer<()> {
    let Some(url) = paypal(&url) else {
        return Ok(core::said("Only PayPal can be opened to pay.")?);
    };
    let failed = |cause: tauri::Error| core::said::<()>(format!("PayPal could not be opened: {cause}"));
    if let Some(open) = app.get_webview_window("paypal") {
        open.navigate(url).or_else(failed)?;
        return Ok(open.set_focus().or_else(failed)?);
    }
    let handle = app.clone();
    let window = WebviewWindowBuilder::new(&app, "paypal", WebviewUrl::External(url))
        .title("Pay with PayPal")
        .inner_size(480.0, 720.0)
        .center()
        // A bank may ask on a page of its own, so any encrypted page may follow.
        .on_navigation(move |to| {
            let back = to.path() == "/settings/plan"
                && !to.host_str().is_some_and(|host| host.ends_with("paypal.com"));
            if back {
                let handle = handle.clone();
                tauri::async_runtime::spawn(async move {
                    if let Some(window) = handle.get_webview_window("paypal") {
                        let _ = window.close();
                    }
                });
            }
            !back && to.scheme() == "https"
        })
        .build();
    Ok(window.map(drop).or_else(failed)?)
}

/// Minecraft for Windows is a program of the Microsoft Store, which has an address of its own.
#[tauri::command(async)]
fn open_bedrock(app: AppHandle) -> Answer<()> {
    if Platform::here().os != "windows" {
        return no("Minecraft for Windows only runs on Windows.");
    }
    Ok(app.opener().open_url("minecraft:", None::<&str>)?)
}

#[tauri::command]
async fn versions_of_game(launcher: Of<'_>) -> Answer<Versions> {
    Ok(versions::list(&launcher.client, versions::MANIFEST, &launcher.dir).await?)
}

#[tauri::command]
async fn builds(launcher: Of<'_>, loader: Loader, game: String) -> Answer<Vec<Build>> {
    Ok(loader::builds(&launcher.client, loader, &game).await?)
}

// Instances

#[tauri::command(async)]
fn instances(launcher: Of) -> Vec<Instance> {
    launcher.instances.list()
}

#[tauri::command(async)]
fn instance(launcher: Of, id: String) -> Answer<Instance> {
    Ok(launcher.instances.look(&id)?)
}

/// Only makes it; `install` gets its files.
#[tauri::command(async)]
fn create(
    launcher: Of,
    name: String,
    game: String,
    loader: Loader,
    build: Option<String>,
) -> Answer<Instance> {
    let instance = Instance {
        name,
        game,
        loader,
        build,
        ..Instance::default()
    };
    Ok(launcher.instances.create(instance)?)
}

#[tauri::command(async)]
fn change(launcher: Of, id: String, options: Options) -> Answer<Instance> {
    Ok(launcher.instances.change(&id, options)?)
}

#[tauri::command]
async fn delete(launcher: Of<'_>, id: String) -> Answer<()> {
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let work = async { Ok(launcher.instances.delete(&id)?) };
    launcher
        .job("Deleting an instance".into(), Some(&id), &progress, work)
        .await
}

#[tauri::command]
async fn move_to(
    launcher: Of<'_>,
    id: String,
    game: String,
    loader: Loader,
    build: Option<String>,
) -> Answer<Instance> {
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let title = format!("Changing the version of {}", launcher.instances.get(&id)?.name);
    let work = async {
        launcher.instances.restore_point(&id)?;
        launcher.instances.move_to(&id, game, loader, build)?;
        Ok(launcher.installer(&progress).install(&id, false).await?)
    };
    launcher.job(title, Some(&id), &progress, work).await
}

#[tauri::command]
async fn install(launcher: Of<'_>, id: String, repair: bool) -> Answer<Instance> {
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let does = if repair { "Repairing" } else { "Installing" };
    let title = format!("{does} {}", launcher.instances.get(&id)?.name);
    let work = async { Ok(launcher.installer(&progress).install(&id, repair).await?) };
    launcher.job(title, Some(&id), &progress, work).await
}

#[tauri::command]
async fn play(window: WebviewWindow, launcher: Of<'_>, request: Request<'_>) -> Answer<()> {
    let Play { id, mode, world } = whole(&request)?;
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let title = format!("Starting {}", launcher.instances.get(&id)?.name);
    let work = async {
        // Another click may have waited for its turn meanwhile.
        launcher.idle(&id)?;
        let who = launcher.who(mode).await?;
        begin(&window, &launcher, &id, &progress, &who, To::World(world)).await
    };
    launcher.job(title, Some(&id), &progress, work).await
}

/// What stands between somebody and a server. Nothing of it means that the game started.
#[derive(Default, Serialize)]
struct Joining {
    instance: Option<String>,
    /// Mods that no site knows.
    strangers: Vec<Asks>,
    /// Mods whose makers want them to be fetched from their own page.
    by_hand: Vec<Asks>,
}

/// Starts the game on a server, in an instance that is only for it and has the mods of the server.
#[tauri::command]
async fn join_server(window: WebviewWindow, launcher: Of<'_>, request: Request<'_>) -> Answer<Joining> {
    let Join { code, mode, trusted } = whole(&request)?;
    let site = &launcher.modkitsu;
    let progress = Arc::<Progress>::default();
    let work = async {
        progress.at("Asking the server what it needs");
        let page = site.server_page(&code).await?;
        page.check(mode)?;
        let who = launcher.who(mode).await?;
        // Before anything is downloaded in vain.
        let door = match page.relay {
            true => Some(Door::open(site, &page.id).await?),
            false => None,
        };
        let mods = site.server_mods(&page).await?;
        let mut instance = launcher.instances.of_server(&page.id);
        if let Some(there) = &instance {
            launcher.idle(&there.id)?;
            instance = Some(launcher.instances.look(&there.id)?);
        }
        let mut strangers = strangers(&mods, instance.as_ref());
        strangers.retain(|m| !trusted.contains(&m.sha512));
        if !strangers.is_empty() {
            return Ok(Joining {
                strangers,
                ..Joining::default()
            });
        }
        let (game, loader) = (page.game_version.clone(), page.loader());
        let instance = match instance {
            Some(i) if (&i.game, i.loader) == (&game, loader) => i,
            // The server moved on, and its instance with it.
            Some(i) => launcher.instances.move_to(&i.id, game, loader, None)?,
            None => launcher.instances.create(Instance {
                name: page.title.clone(),
                icon: match page.icon.as_str() {
                    "" => String::new(),
                    path => format!("{}{path}", site.site),
                },
                game,
                loader,
                server: Some(Home {
                    id: page.id.clone(),
                    ..Home::default()
                }),
                ..Instance::default()
            })?,
        };
        let id = instance.id;
        let by_hand = by_hand(&mods, &launcher.instances.look(&id)?);
        if !by_hand.is_empty() {
            return Ok(Joining {
                instance: Some(id),
                by_hand,
                ..Joining::default()
            });
        }
        launcher
            .instances
            .follow(&launcher.client, site, &page, &id, &mods, &progress)
            .await?;
        let address = match &door {
            Some(door) => door.address()?,
            None => page.address.clone(),
        };
        launcher.instances.list_server(&id, &page.title, &address)?;
        begin(
            &window,
            &launcher,
            &id,
            &progress,
            &who,
            To::Server(address, door),
        )
        .await?;
        Ok(Joining::default())
    };
    launcher
        .job("Joining a server".into(), None, &progress, work)
        .await
}

/// Lets friends into the world that this game opened to its network. Returns the code for them.
#[tauri::command]
async fn world_open(launcher: Of<'_>, id: String) -> Answer<String> {
    if let Some(code) = world_code(launcher.clone(), id.clone()) {
        return Ok(code);
    }
    let log = launcher.instances.log(&id, "logs/launcher.log")?;
    let Some(port) = relay::lan_port(&log) else {
        return Err(Problem(
            "Open your world first: press Esc in the game, then Open to LAN.".into(),
        ));
    };
    let hosting = relay::host(&launcher.modkitsu, port).await?;
    let code = hosting.code.clone();
    let task = tauri::async_runtime::spawn(hosting.keep());
    let hosted = Hosted {
        code: code.clone(),
        task,
    };
    match lock(&launcher.games).get_mut(&id) {
        Some(game) => game.hosted = Some(hosted),
        None => return Err(Problem("The game is not running.".into())),
    }
    Ok(code)
}

/// The code under which friends can come in now, if they can.
#[tauri::command]
fn world_code(launcher: Of, id: String) -> Option<String> {
    let games = lock(&launcher.games);
    let hosted = games.get(&id)?.hosted.as_ref()?;
    let open = !hosted.task.inner().is_finished();
    open.then(|| hosted.code.clone())
}

#[tauri::command]
fn world_close(launcher: Of, id: String) {
    if let Some(game) = lock(&launcher.games).get_mut(&id) {
        game.hosted = None;
    }
}

/// Starts an instance in the world of a friend.
#[tauri::command]
async fn world_join(
    window: WebviewWindow,
    launcher: Of<'_>,
    id: String,
    code: String,
    mode: AuthMode,
) -> Answer<()> {
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let work = async {
        launcher.idle(&id)?;
        let who = launcher.who(mode).await?;
        let code = code.trim().to_ascii_uppercase();
        let door = Door::open(&launcher.modkitsu, &format!("{}{code}", relay::WORLD)).await?;
        let to = To::Server(door.address()?, Some(door));
        begin(&window, &launcher, &id, &progress, &who, to).await
    };
    let title = "Joining a friend".into();
    launcher.job(title, Some(&id), &progress, work).await
}

enum To {
    World(Option<String>),
    /// Where the game finds it, and the door that has to stay open for that.
    Server(String, Option<Door>),
}

/// What Linux can put before the game.
fn through(instance: &Instance) -> Vec<&'static str> {
    if !cfg!(target_os = "linux") {
        return Vec::new();
    }
    [
        (instance.gamemode, "gamemoderun"),
        (instance.mangohud, "mangohud"),
    ]
    .into_iter()
    .filter_map(|(on, program)| on.then_some(program))
    .collect()
}

async fn begin(
    window: &WebviewWindow,
    launcher: &Launcher,
    id: &str,
    progress: &Arc<Progress>,
    who: &LaunchAuth,
    to: To,
) -> Answer<()> {
    let installer = launcher.installer(progress);
    let mut instance = launcher.instances.get(id)?;
    if !instance.installed {
        instance = installer.install(id, false).await?;
    }
    let meta = launcher.instances.meta(id)?;
    let java = installer.java(&instance, &meta).await?;
    progress.at("Starting the game");
    let log = launcher.instances.log_file(id)?;
    let (world, server, door) = match to {
        To::World(world) => (world, None, None),
        To::Server(address, door) => (None, Some(address), door),
    };
    let child = Launch {
        meta: &meta,
        shared: &Shared::of(&launcher.dir),
        platform: Platform::here(),
        java: &java,
        game: &launcher.instances.game(id)?,
        natives: &launcher.instances.dir(id)?.join("natives"),
        memory: instance.memory(),
        java_args: &split(&instance.java_args),
        size: instance.size,
        world: world.as_deref(),
        server: server.as_deref(),
        through: &through(&instance),
    }
    .start(&who.session()?, log)?;
    instance.played = Some(now());
    launcher.instances.save(&instance)?;
    let stop = Arc::new(Notify::new());
    lock(&launcher.games).insert(
        id.to_owned(),
        Game {
            started: now(),
            stop: stop.clone(),
            hosted: None,
        },
    );
    tauri::async_runtime::spawn(watch(
        window.app_handle().clone(),
        id.to_owned(),
        child,
        stop,
        door,
    ));
    if lock(&launcher.settings).hide_in_game {
        let _ = window.hide();
    }
    Ok(())
}

/// Waits for the end of a game and says why, if it was no good one.
async fn watch(
    app: AppHandle,
    id: String,
    mut child: tokio::process::Child,
    stop: Arc<Notify>,
    door: Option<Door>,
) {
    let started = now();
    let launcher = app.state::<Launcher>();
    let shown = if lock(&launcher.settings).discord {
        launcher
            .instances
            .get(&id)
            .ok()
            .and_then(|i| discord::show(format!("Minecraft {} — {}", i.game, i.name), started))
    } else {
        None
    };
    let way = async {
        match door {
            Some(door) => door.keep(&launcher.modkitsu).await,
            None => std::future::pending().await,
        }
    };
    let ended = tokio::select! {
        ended = child.wait() => ended.ok(),
        () = stop.notified() => {
            let _ = child.kill().await;
            None
        }
        never = way => match never {},
    };
    drop(shown);
    let last = {
        let mut games = lock(&launcher.games);
        games.remove(&id);
        games.is_empty()
    };
    // Back once nothing is played any more, or to say what went wrong.
    let crashed = ended.is_some_and(|e| !e.success());
    if crashed || (last && lock(&launcher.settings).hide_in_game) {
        crate::show(&app);
    }
    let Ok(mut instance) = launcher.instances.get(&id) else {
        return;
    };
    instance.played_seconds += now().saturating_sub(started);
    let _ = launcher.instances.save(&instance);
    if crashed {
        let log = launcher
            .instances
            .log(&id, "logs/launcher.log")
            .unwrap_or_default();
        *lock(&launcher.crash) = Some(Crash {
            instance: id,
            name: instance.name,
            words: explain(&log),
        });
    }
}

#[tauri::command]
fn stop_game(launcher: Of, id: String) {
    if let Some(game) = lock(&launcher.games).get(&id) {
        game.stop.notify_one();
    }
}

// What is in them

#[tauri::command(async)]
fn switch(launcher: Of, id: String, kind: Kind, file: String, on: bool) -> Answer<Instance> {
    launcher.idle(&id)?;
    Ok(launcher.instances.switch(&id, kind, &file, on)?)
}

#[tauri::command(async)]
fn remove(launcher: Of, id: String, kind: Kind, file: String) -> Answer<Instance> {
    launcher.idle(&id)?;
    Ok(launcher.instances.remove(&id, kind, &file)?)
}

#[tauri::command]
async fn add(
    launcher: Of<'_>,
    id: String,
    source: Source,
    project: String,
    release: Option<String>,
) -> Answer<Instance> {
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let title = format!("Adding to {}", launcher.instances.get(&id)?.name);
    let work = async {
        progress.at("Looking for what it needs");
        let instance = launcher.instances.look(&id)?;
        let plan = launcher
            .sites
            .plan(source, &project, release.as_deref(), &instance)
            .await?;
        Ok(launcher
            .instances
            .add(&launcher.client, &id, plan, &progress)
            .await?)
    };
    launcher.job(title, Some(&id), &progress, work).await
}

/// Asks for files of the person's own. None if they changed their mind.
#[tauri::command]
async fn add_files(app: AppHandle, launcher: Of<'_>, id: String, kind: Kind) -> Answer<Option<Instance>> {
    launcher.idle(&id)?;
    let (name, extension) = if kind == Kind::Mod {
        ("Mods", "jar")
    } else {
        ("Packs", "zip")
    };
    let (tell, chosen) = tokio::sync::oneshot::channel();
    app.dialog()
        .file()
        .add_filter(name, &[extension])
        .pick_files(|files| {
            let _ = tell.send(files);
        });
    let Some(files) = chosen.await? else {
        return Ok(None);
    };
    let progress = Arc::<Progress>::default();
    let title = format!("Adding to {}", launcher.instances.get(&id)?.name);
    let work = async {
        for file in files {
            launcher.instances.take(&id, kind, &file.into_path()?)?;
        }
        Ok(Some(
            pack::recognise(&launcher.sites, &launcher.instances, &id).await?,
        ))
    };
    launcher.job(title, Some(&id), &progress, work).await
}

/// Asks the sites about files that the person put into its folders without the launcher.
#[tauri::command]
async fn recognise(launcher: Of<'_>, id: String) -> Answer<Instance> {
    Ok(pack::recognise(&launcher.sites, &launcher.instances, &id).await?)
}

/// What the page tells about a file that was dropped on it, and the file itself in a place of its own.
/// ponytail: the page hands over the whole file, so a modpack of gigabytes needs as much memory. The paths
/// that Tauri tells instead would do, but then no page could take a drop by itself.
fn dropped(
    launcher: &Launcher,
    request: &Request,
) -> Answer<(HashMap<String, String>, tempfile::NamedTempFile)> {
    let InvokeBody::Raw(file) = request.body() else {
        return no("There is no file.");
    };
    // As a query, since a header takes no letters beyond ASCII.
    let about = request.headers().get("about").and_then(|v| v.to_str().ok());
    let about = tauri::Url::parse(&format!("drop:?{}", about.unwrap_or_default()))?;
    let mut place = tempfile::NamedTempFile::new_in(&launcher.dir)?;
    place.write_all(file)?;
    Ok((about.query_pairs().into_owned().collect(), place))
}

/// Puts a dropped file where its content belongs, and says where that is.
#[tauri::command]
async fn drop_file(launcher: Of<'_>, request: Request<'_>) -> Answer<Dropped> {
    let (about, file) = dropped(&launcher, &request)?;
    let said = |name| about.get(name).map(String::as_str).unwrap_or_default();
    launcher.idle(said("id"))?;
    Ok(launcher.instances.put(said("id"), said("name"), file.path())?)
}

/// Makes an instance out of a dropped modpack.
#[tauri::command]
async fn drop_pack(launcher: Of<'_>, request: Request<'_>) -> Answer<Instance> {
    let (_, file) = dropped(&launcher, &request)?;
    unpack(&launcher, file.path()).await
}

#[tauri::command]
async fn updates(launcher: Of<'_>, id: String) -> Answer<Vec<Update>> {
    let instance = launcher.instances.look(&id)?;
    Ok(launcher.sites.updates(&instance).await?)
}

/// Of the files named, or of all.
#[tauri::command]
async fn update(launcher: Of<'_>, id: String, files: Option<Vec<String>>) -> Answer<Instance> {
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let title = format!("Updating {}", launcher.instances.get(&id)?.name);
    let work = async {
        progress.at("Looking for updates");
        let instance = launcher.instances.look(&id)?;
        let (mut wanted, mut seen) = (Vec::new(), HashSet::new());
        for update in launcher.sites.updates(&instance).await? {
            if files.as_ref().is_some_and(|f| !f.contains(&update.file)) {
                continue;
            }
            let new = update.release;
            // Again with what it needs: that can be more than before.
            let plan = launcher
                .sites
                .plan(new.source, &new.project, Some(&new.id), &instance)
                .await?;
            wanted.extend(
                plan.into_iter()
                    .filter(|w| seen.insert(w.release.project.clone())),
            );
        }
        if !wanted.is_empty() {
            launcher.instances.restore_point(&id)?;
        }
        Ok(launcher
            .instances
            .add(&launcher.client, &id, wanted, &progress)
            .await?)
    };
    launcher.job(title, Some(&id), &progress, work).await
}

#[tauri::command]
async fn search(launcher: Of<'_>, query: Query) -> Answer<Found> {
    Ok(launcher.sites.search(&query).await?)
}

#[tauri::command]
async fn project(launcher: Of<'_>, source: Source, id: String) -> Answer<Project> {
    Ok(launcher.sites.whole_project(source, &id).await?)
}

/// Only what a list needs, for the many projects another one asks for.
#[tauri::command]
async fn brief(launcher: Of<'_>, source: Source, id: String) -> Answer<Project> {
    Ok(launcher.sites.project(source, &id).await?)
}

#[tauri::command]
async fn tags(launcher: Of<'_>) -> Answer<Vec<Tag>> {
    Ok(launcher.sites.tags().await?)
}

#[tauri::command]
async fn releases(launcher: Of<'_>, source: Source, project: String) -> Answer<Vec<Release>> {
    Ok(launcher.sites.releases(source, &project, None).await?)
}

// Modpacks

/// Saves the file of a release where the person wants it, and says where. None if they changed their mind.
#[tauri::command]
async fn save_release(
    app: AppHandle,
    launcher: Of<'_>,
    source: Source,
    release: String,
) -> Answer<Option<String>> {
    let file = launcher.sites.release(source, &release).await?.file;
    if file.url.is_empty() {
        return no("Its author lets only its own site hand it out. Open its page to download it.");
    }
    let (tell, chosen) = tokio::sync::oneshot::channel();
    app.dialog().file().set_file_name(&file.name).save_file(|path| {
        let _ = tell.send(path);
    });
    let Some(path) = chosen.await? else {
        return Ok(None);
    };
    let path = path.into_path()?;
    let progress = Arc::<Progress>::default();
    let work = async {
        progress.at("Downloading");
        let wanted = File {
            url: file.url.clone(),
            path: path.clone(),
            sum: file.sum(),
            size: Some(file.size),
            ..File::default()
        };
        Ok(download::fetch(&launcher.client, vec![wanted], &progress).await?)
    };
    launcher
        .job(format!("Downloading {}", file.name), None, &progress, work)
        .await?;
    Ok(Some(path.display().to_string()))
}

#[tauri::command]
async fn install_pack(
    launcher: Of<'_>,
    source: Source,
    project: String,
    release: Option<String>,
) -> Answer<Instance> {
    let progress = Arc::<Progress>::default();
    let about = launcher.sites.project(source, &project).await?;
    let work = async {
        progress.at("Downloading the modpack");
        let release = match release {
            Some(id) => launcher.sites.release(source, &id).await?,
            None => {
                let all = launcher.sites.releases(source, &about.id, None).await?;
                let newest = all
                    .iter()
                    .find(|r| r.channel == "release")
                    .or(all.first())
                    .cloned();
                let Some(newest) = newest else {
                    return no(format!("{} has no version yet.", about.title));
                };
                newest
            }
        };
        let path = launcher
            .dir
            .join("cache")
            .join(format!("{}.pack", release.file.sha512));
        let file = File {
            url: release.file.url.clone(),
            path: path.clone(),
            sum: release.file.sum(),
            size: Some(release.file.size),
            ..File::default()
        };
        download::fetch(&launcher.client, vec![file], &progress).await?;
        let from = Pack {
            source,
            project: about.id,
            release: release.id,
            number: release.number,
        };
        let from = Some((from, about.icon));
        let made = pack::import(&launcher.sites, &launcher.instances, &path, from, &progress).await;
        let _ = fs::remove_file(path);
        Ok(launcher.installer(&progress).install(&made?.id, false).await?)
    };
    launcher
        .job(format!("Installing {}", about.title), None, &progress, work)
        .await
}

/// Asks for a modpack on this computer. None if they changed their mind.
#[tauri::command]
async fn import(app: AppHandle, launcher: Of<'_>) -> Answer<Option<Instance>> {
    let (tell, chosen) = tokio::sync::oneshot::channel();
    app.dialog()
        .file()
        .add_filter("Modpacks", &["mrpack", "zip"])
        .pick_file(|file| {
            let _ = tell.send(file);
        });
    let Some(file) = chosen.await? else {
        return Ok(None);
    };
    unpack(&launcher, &file.into_path()?).await.map(Some)
}

async fn unpack(launcher: &Launcher, file: &Path) -> Answer<Instance> {
    let progress = Arc::<Progress>::default();
    let work = async {
        let made = pack::import(&launcher.sites, &launcher.instances, file, None, &progress).await?;
        Ok(launcher.installer(&progress).install(&made.id, false).await?)
    };
    launcher
        .job("Installing a modpack".into(), None, &progress, work)
        .await
}

/// Where it was saved. None if they changed their mind.
#[tauri::command]
async fn export(
    app: AppHandle,
    launcher: Of<'_>,
    id: String,
    source: Source,
    version: String,
) -> Answer<Option<PathBuf>> {
    let extension = if source == Source::Modrinth {
        "mrpack"
    } else {
        "zip"
    };
    let (tell, chosen) = tokio::sync::oneshot::channel();
    let suggested = format!("{id}-{}.{extension}", version.trim());
    app.dialog()
        .file()
        .set_file_name(suggested)
        .add_filter("Modpack", &[extension])
        .save_file(|file| {
            let _ = tell.send(file);
        });
    let Some(file) = chosen.await? else {
        return Ok(None);
    };
    let (file, progress) = (file.into_path()?, Arc::<Progress>::default());
    let title = format!("Exporting {}", launcher.instances.get(&id)?.name);
    let work = async {
        progress.at("Writing the modpack");
        pack::export(&launcher.sites, &launcher.instances, &id, source, &version, &file).await?;
        Ok(Some(file))
    };
    launcher.job(title, Some(&id), &progress, work).await
}

// Worlds, logs and folders

#[tauri::command(async)]
fn worlds(launcher: Of, id: String) -> Answer<Vec<World>> {
    Ok(launcher.instances.worlds(&id)?)
}

/// The running game would write its own over them when it ends.
#[tauri::command(async)]
fn copy_keys(launcher: Of, id: String, from: String) -> Answer<usize> {
    launcher.idle(&id)?;
    Ok(launcher.instances.copy_keys(&from, &id)?)
}

#[tauri::command]
async fn back_up(launcher: Of<'_>, id: String) -> Answer<()> {
    launcher.idle(&id)?;
    let progress = Arc::<Progress>::default();
    let title = format!("Copying the worlds of {}", launcher.instances.get(&id)?.name);
    let work = async {
        progress.at("Writing the copy");
        let instances = launcher.instances.clone();
        let id = id.clone();
        let made = tauri::async_runtime::spawn_blocking(move || instances.back_up(&id)).await??;
        if made.is_none() {
            no("There are no worlds yet.")
        } else {
            Ok(())
        }
    };
    launcher.job(title, Some(&id), &progress, work).await
}

#[tauri::command(async)]
fn logs(launcher: Of, id: String) -> Answer<Vec<String>> {
    Ok(launcher.instances.logs(&id)?)
}

#[tauri::command(async)]
fn log(launcher: Of, id: String, name: String) -> Answer<String> {
    Ok(launcher.instances.log(&id, &name)?)
}

#[tauri::command(async)]
fn open_folder(app: AppHandle, launcher: Of, id: String, folder: String) -> Answer<()> {
    let path = match folder.as_str() {
        "backups" => launcher.instances.dir(&id)?.join("backups"),
        "" => launcher.instances.game(&id)?,
        "mods" | "resourcepacks" | "shaderpacks" | "saves" | "screenshots" | "logs" => {
            launcher.instances.game(&id)?.join(folder)
        }
        _ => return no("There is no such folder."),
    };
    fs::create_dir_all(&path)?;
    Ok(app.opener().open_path(path.to_string_lossy(), None::<&str>)?)
}

// The account of the game

#[derive(Serialize)]
struct Players {
    /// Whether Microsoft knows this build of the launcher.
    ready: bool,
    /// Whether this build starts Mojang's demo for whoever has no account.
    demo: bool,
    #[serde(flatten)]
    accounts: Accounts,
}

fn players(launcher: &Launcher) -> Players {
    Players {
        ready: launcher.auth.ready(),
        demo: cfg!(feature = "demo"),
        accounts: launcher.auth.accounts(),
    }
}

#[tauri::command(async)]
fn accounts(launcher: Of) -> Players {
    players(&launcher)
}

#[tauri::command]
async fn sign_in(app: AppHandle, launcher: Of<'_>) -> Answer<Players> {
    launcher.auth.sign_in(|url| browse(&app, url)).await?;
    crate::show(&app);
    Ok(players(&launcher))
}

#[tauri::command(async)]
fn choose_account(launcher: Of, uuid: Option<String>) -> Answer<Players> {
    launcher.auth.choose(uuid)?;
    Ok(players(&launcher))
}

/// Asks Xbox and Mojang again, for a new picture or a skin changed elsewhere. Without a connection all stays.
#[tauri::command]
async fn refresh_account(launcher: Of<'_>) -> Answer<Players> {
    if launcher.auth.accounts().active.is_some() {
        launcher.auth.player().await?;
    }
    Ok(players(&launcher))
}

#[tauri::command]
async fn forget_account(launcher: Of<'_>, uuid: String) -> Answer<Players> {
    launcher.auth.forget(&uuid).await?;
    Ok(players(&launcher))
}

/// Nothing at all, not even a name.
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Nothing {}

fn lease(launcher: &Launcher) -> LeaseStatus {
    launcher.offline.status(launcher.modkitsu.account().as_deref())
}

#[tauri::command(async)]
fn get_offline_lease_status(launcher: Of) -> LeaseStatus {
    lease(&launcher)
}

/// Asks ModKitsu which name the account that is signed in plays offline with, and to sign for it again.
#[tauri::command]
async fn sync_offline_identity(launcher: Of<'_>, request: Request<'_>) -> Answer<LeaseStatus> {
    let Nothing {} = whole(&request)?;
    launcher.offline.sync(&launcher.modkitsu).await?;
    Ok(lease(&launcher))
}

#[tauri::command]
async fn wear_in_game(launcher: Of<'_>, png: Vec<u8>, slim: bool) -> Answer<Account> {
    Ok(launcher.auth.wear(png, slim).await?)
}

#[tauri::command]
async fn cape_in_game(launcher: Of<'_>, id: Option<String>) -> Answer<Players> {
    launcher.auth.wear_cape(id.as_deref()).await?;
    Ok(players(&launcher))
}

/// The page may not read pictures of other sites, which drawing them on a model needs.
#[tauri::command]
async fn skin_picture(launcher: Of<'_>, url: String) -> Answer<Response> {
    let ours = format!("{}/", launcher.modkitsu.site);
    if !url.starts_with("https://textures.minecraft.net/") && !url.starts_with(&ours) {
        return no("This is no address of a skin.");
    }
    let answer = launcher.client.get(url).send().await?.error_for_status()?;
    Ok(Response::new(small(answer, 1 << 20).await?))
}

// The account of ModKitsu

#[tauri::command]
async fn me(launcher: Of<'_>) -> Answer<Option<Me>> {
    Ok(launcher.modkitsu.me().await?)
}

#[tauri::command]
fn modkitsu_accounts(launcher: Of) -> Vec<Saved> {
    launcher.modkitsu.accounts()
}

#[tauri::command]
async fn modkitsu_switch(launcher: Of<'_>, id: String) -> Answer<()> {
    // The one before is no longer here for its friends.
    if launcher.modkitsu.signed_in() {
        let _ = launcher.modkitsu.appear(None).await;
    }
    launcher.modkitsu.switch(&id)?;
    appear(&launcher, false).await;
    Ok(())
}

#[tauri::command]
async fn modkitsu_sign_in(app: AppHandle, launcher: Of<'_>) -> Answer<Me> {
    let me = launcher.modkitsu.sign_in(|url| browse(&app, url)).await?;
    crate::show(&app);
    Ok(me)
}

#[tauri::command]
async fn modkitsu_sign_out(launcher: Of<'_>) -> Answer<()> {
    Ok(launcher.modkitsu.sign_out().await?)
}

/// What the pages about ModKitsu show and change; the core lists all that is possible.
#[tauri::command]
async fn ask(launcher: Of<'_>, of: Asked) -> Answer<Answered> {
    Ok(launcher.modkitsu.ask(of).await?)
}

/// Sends a file of a project. Its bytes are the body, as JSON would make them four times as large.
// shortcut: the whole file is in memory and nobody hears how far it is; send it in parts if people upload
// more than some hundred megabytes from here.
/// Tells what a server writes until it ends, or until the page wants something else: `turn` grows each time,
/// and without a server nothing is read any more. An empty list says that the reading began.
#[tauri::command]
async fn console(
    launcher: Of<'_>,
    turn: u64,
    server: Option<String>,
    lines: Channel<Vec<String>>,
) -> Answer<()> {
    let site = &launcher.modkitsu;
    let asked = server.map(|server| async move { site.console(&server).await });
    follow(&launcher.console, turn, asked, lines).await
}

/// The same for the news of what changed; it answers with the code the site ended it with.
#[tauri::command]
async fn live(launcher: Of<'_>, turn: u64, on: bool, lines: Channel<Vec<String>>) -> Answer<u16> {
    launcher.live.send_modify(|now| *now = turn.max(*now));
    if !on {
        return Ok(0);
    }
    let mut turns = launcher.live.subscribe();
    let talk = async {
        let mut asks = launcher.asks.subscribe();
        let mut site = launcher.modkitsu.live().await?;
        lines.send(Vec::new())?;
        loop {
            tokio::select! {
                _ = asks.changed() => {
                    let what = asks.borrow_and_update().clone();
                    site.ask(what).await?;
                }
                heard = site.next() => match heard? {
                    Heard::News(news) => lines.send(vec![news])?,
                    Heard::End(code) => return Ok(code),
                },
            }
        }
    };
    tokio::select! {
        done = talk => done,
        _ = turns.wait_for(|now| *now != turn) => Ok(0),
    }
}

/// Says over `live` what the page wants to hear of.
#[tauri::command]
fn ask_live(launcher: Of, what: String) {
    launcher.asks.send_replace(what);
}

async fn follow(
    now: &watch::Sender<u64>,
    turn: u64,
    asked: Option<impl Future<Output = modkitsu_core::Result<reqwest::Response>>>,
    lines: Channel<Vec<String>>,
) -> Answer<()> {
    now.send_modify(|now| *now = turn.max(*now));
    let Some(asked) = asked else { return Ok(()) };
    let mut turns = now.subscribe();
    let read = async {
        let mut answer = asked.await?;
        lines.send(Vec::new())?;
        let mut parts = Lines::default();
        // The site says at least every 25 seconds that it is still there.
        while let Some(piece) = tokio::time::timeout(Duration::from_secs(60), answer.chunk()).await?? {
            let new = parts.take(&piece);
            if !new.is_empty() {
                lines.send(new)?;
            }
        }
        Ok(())
    };
    tokio::select! {
        done = read => done,
        _ = turns.wait_for(|now| *now != turn) => Ok(()),
    }
}

/// A small file on a server, to be changed on the page.
#[tauri::command]
async fn server_file(launcher: Of<'_>, server: String, query: String) -> Answer<Response> {
    let answer = launcher.modkitsu.server_file(&server, &query).await?;
    Ok(Response::new(small(answer, 1 << 20).await?))
}

// ponytail: the page hands over the whole file, so one of some gigabytes needs as much memory. Choosing
// it here and sending it in pieces would not.
#[tauri::command]
async fn put_server_file(launcher: Of<'_>, request: Request<'_>) -> Answer<()> {
    let InvokeBody::Raw(file) = request.body() else {
        return no("There is no file.");
    };
    let said = |name| request.headers().get(name).and_then(|v| v.to_str().ok());
    let (server, query) = (
        said("server").unwrap_or_default(),
        said("query").unwrap_or_default(),
    );
    Ok(launcher
        .modkitsu
        .put_server_file(server, query, file.clone())
        .await?)
}

/// Saves a file or a snapshot of a server where the person says; false if they changed their mind.
#[tauri::command]
async fn save_server_file(
    app: AppHandle,
    launcher: Of<'_>,
    server: String,
    query: String,
    snapshot: Option<String>,
    name: String,
) -> Answer<bool> {
    let (tell, chosen) = tokio::sync::oneshot::channel();
    app.dialog().file().set_file_name(&name).save_file(|path| {
        let _ = tell.send(path);
    });
    let Some(path) = chosen.await? else {
        return Ok(false);
    };
    let path = path.into_path()?;
    // Beside it until it is whole, so that nothing that was there is lost to half a file.
    let mut part = path.clone().into_os_string();
    part.push(".part");
    let progress = Arc::<Progress>::default();
    let work = async {
        progress.at("Downloading");
        let mut answer = match &snapshot {
            Some(snapshot) => launcher.modkitsu.snapshot(&server, snapshot).await?,
            None => launcher.modkitsu.server_file(&server, &query).await?,
        };
        progress
            .total
            .store(answer.content_length().unwrap_or_default(), Relaxed);
        let mut file = fs::File::create(&part)?;
        while let Some(piece) = answer.chunk().await? {
            file.write_all(&piece)?;
            progress.done.fetch_add(piece.len() as u64, Relaxed);
        }
        file.sync_all()?;
        drop(file);
        Ok(fs::rename(&part, &path)?)
    };
    let done = launcher
        .job(format!("Downloading {name}"), None, &progress, work)
        .await;
    if done.is_err() {
        let _ = fs::remove_file(&part);
    }
    done.map(|()| true)
}

#[tauri::command]
async fn send_file(launcher: Of<'_>, request: Request<'_>) -> Answer<()> {
    let InvokeBody::Raw(file) = request.body() else {
        return no("There is no file.");
    };
    let to = request.headers().get("to").and_then(|to| to.to_str().ok());
    Ok(launcher
        .modkitsu
        .send_file(to.unwrap_or_default(), file.clone())
        .await?)
}

#[tauri::command]
async fn skins(launcher: Of<'_>) -> Answer<Vec<Skin>> {
    Ok(launcher.modkitsu.skins().await?)
}

#[tauri::command]
async fn add_skin(launcher: Of<'_>, name: String, slim: bool, edition: String, png: Vec<u8>) -> Answer<()> {
    Ok(launcher.modkitsu.add_skin(&name, slim, &edition, png).await?)
}

#[tauri::command]
async fn player_skin(launcher: Of<'_>, name: String) -> Answer<Worn> {
    Ok(launcher.auth.player_skin(&name).await?)
}

/// For Bedrock Edition, which takes a skin from a file only. False if the person changed their mind.
#[tauri::command]
async fn save_skin(app: AppHandle, name: String, png: Vec<u8>) -> Answer<bool> {
    let (tell, chosen) = tokio::sync::oneshot::channel();
    // What the person named it may hold what no file name does.
    let file: String = name
        .chars()
        .filter(|c| c.is_alphanumeric() || " -_".contains(*c))
        .collect();
    app.dialog()
        .file()
        .set_file_name(format!("{}.png", if file.is_empty() { "skin" } else { &file }))
        .add_filter("PNG", &["png"])
        .save_file(|path| {
            let _ = tell.send(path);
        });
    let Some(path) = chosen.await? else {
        return Ok(false);
    };
    std::fs::write(path.into_path()?, png)?;
    Ok(true)
}

#[tauri::command]
async fn wear(launcher: Of<'_>, id: String) -> Answer<()> {
    Ok(launcher.modkitsu.wear(&id).await?)
}

#[tauri::command]
async fn delete_skin(launcher: Of<'_>, id: String) -> Answer<()> {
    Ok(launcher.modkitsu.delete_skin(&id).await?)
}
