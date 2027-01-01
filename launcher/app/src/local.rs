//! Commands for what is done with instances on this computer alone.

use std::{fs, path::PathBuf, sync::Arc};

use modkitsu_core::{
    content::Kind,
    download::Progress,
    instance::Instance,
    local::{self, Bisect, Screenshot},
    pack,
    share::{Contents, Entry, Link},
};
use tauri::{AppHandle, Manager, State, ipc::Response};
use tauri_plugin_dialog::DialogExt;

use crate::state::{Answer, Launcher, Problem};

type Of<'a> = State<'a, Launcher>;

#[tauri::command(async)]
pub fn pin(launcher: Of, id: String, kind: Kind, file: String, pinned: bool) -> Answer<Instance> {
    Ok(launcher.instances.pin(&id, kind, &file, pinned)?)
}

#[tauri::command]
pub async fn duplicate(launcher: Of<'_>, id: String) -> Answer<Instance> {
    launcher.idle(&id)?;
    let progress = Default::default();
    let title = format!("Copying {}", launcher.instances.get(&id)?.name);
    let work = async { Ok(launcher.instances.duplicate(&id)?) };
    launcher.job(title, Some(&id), &progress, work).await
}

/// Asks for the folder of an instance of another launcher. None if they changed their mind.
#[tauri::command]
pub async fn bring(app: AppHandle, launcher: Of<'_>) -> Answer<Option<Instance>> {
    let (tell, chosen) = tokio::sync::oneshot::channel();
    app.dialog().file().pick_folder(|folder| {
        let _ = tell.send(folder);
    });
    let Some(folder) = chosen.await? else {
        return Ok(None);
    };
    let from = folder.into_path()?;
    let progress = Default::default();
    let work = async {
        let made = local::bring(&launcher.instances, &from)?;
        // Without a connection they stay the person's own files until the instance is looked at.
        Ok(Some(
            pack::recognise(&launcher.sites, &launcher.instances, &made.id)
                .await
                .unwrap_or(made),
        ))
    };
    launcher
        .job("Moving an instance in".into(), None, &progress, work)
        .await
}

#[tauri::command(async)]
pub fn restore_points(launcher: Of, id: String) -> Answer<Vec<u64>> {
    Ok(launcher.instances.restore_points(&id)?)
}

#[tauri::command(async)]
pub fn restore(launcher: Of, id: String, at: u64) -> Answer<Instance> {
    launcher.idle(&id)?;
    Ok(launcher.instances.restore(&id, at)?)
}

#[tauri::command(async)]
pub fn bisect(launcher: Of, id: String) -> Answer<Option<Bisect>> {
    Ok(launcher.instances.bisect(&id)?)
}

#[tauri::command(async)]
pub fn bisect_start(launcher: Of, id: String) -> Answer<Bisect> {
    launcher.idle(&id)?;
    Ok(launcher.instances.bisect_start(&id)?)
}

#[tauri::command(async)]
pub fn bisect_answer(launcher: Of, id: String, breaks: bool) -> Answer<Bisect> {
    launcher.idle(&id)?;
    Ok(launcher.instances.bisect_answer(&id, breaks)?)
}

#[tauri::command(async)]
pub fn bisect_stop(launcher: Of, id: String) -> Answer<()> {
    launcher.idle(&id)?;
    Ok(launcher.instances.bisect_stop(&id)?)
}

#[tauri::command(async)]
pub fn screenshots(launcher: Of, id: String) -> Answer<Vec<Screenshot>> {
    Ok(launcher.instances.screenshots(&id)?)
}

#[tauri::command(async)]
pub fn screenshot(launcher: Of, id: String, name: String) -> Answer<Response> {
    Ok(Response::new(fs::read(
        launcher.instances.screenshot(&id, &name)?,
    )?))
}

#[tauri::command(async)]
pub fn remove_screenshot(launcher: Of, id: String, name: String) -> Answer<()> {
    Ok(fs::remove_file(launcher.instances.screenshot(&id, &name)?)?)
}

/// Puts a file on the desktop that starts an instance. Returns where.
#[tauri::command(async)]
pub fn shortcut(app: AppHandle, launcher: Of, id: String) -> Answer<PathBuf> {
    let instance = launcher.instances.get(&id)?;
    let link = format!("modkitsu://play/{id}/{}", launcher.instances.play_key(&id)?);
    let name: String = instance
        .name
        .chars()
        .map(|c| {
            if c.is_alphanumeric() || " -_.".contains(c) {
                c
            } else {
                '-'
            }
        })
        .collect();
    let name = name.trim().trim_matches('.');
    let name = if name.is_empty() { &id } else { name };
    let Ok(desktop) = app.path().desktop_dir() else {
        return Err(Problem("This computer has no desktop folder.".into()));
    };
    let (file, content) = if cfg!(windows) {
        (
            format!("{name}.url"),
            format!("[InternetShortcut]\r\nURL={link}\r\n"),
        )
    } else if cfg!(target_os = "macos") {
        (
            format!("{name}.webloc"),
            format!(
                "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\"><dict><key>URL</key><string>{link}</string></dict></plist>\n"
            ),
        )
    } else {
        (
            format!("{name}.desktop"),
            format!("[Desktop Entry]\nType=Application\nName={name}\nExec=xdg-open {link}\nTerminal=false\n"),
        )
    };
    let path = desktop.join(file);
    fs::write(&path, content)?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        fs::set_permissions(&path, fs::Permissions::from_mode(0o755))?;
    }
    Ok(path)
}

/// Whether the key of a `modkitsu://play/` link is that of the instance: only a shortcut of ours knows it.
#[tauri::command(async)]
pub fn may_play(launcher: Of, id: String, key: String) -> bool {
    launcher.instances.play_key(&id).is_ok_and(|k| k == key)
}

// Shared with a code, or kept for other computers

async fn publish(launcher: &Launcher, id: &str) -> Answer<Instance> {
    let what = launcher.instances.gather(id)?;
    let mut instance = launcher.instances.get(id)?;
    let old = instance.share.as_ref().filter(|s| s.mine).map(|s| s.id.clone());
    let entry = launcher.modkitsu.share(old.as_deref(), &what).await?;
    instance.share = Some(Link {
        id: entry.id,
        code: entry.code,
        revision: entry.revision,
        mine: true,
        files: instance
            .items
            .iter()
            .filter(|i| i.source.is_some())
            .map(|i| (i.kind, i.file.clone()))
            .collect(),
    });
    launcher.instances.save(&instance)?;
    Ok(instance)
}

/// Shares it, or brings what is shared up to date.
#[tauri::command]
pub async fn share(launcher: Of<'_>, id: String) -> Answer<Instance> {
    publish(&launcher, &id).await
}

#[tauri::command]
pub async fn unshare(launcher: Of<'_>, id: String) -> Answer<Instance> {
    let mut instance = launcher.instances.get(&id)?;
    if let Some(share) = instance.share.take() {
        if share.mine {
            launcher.modkitsu.unshare(&share.id).await?;
        }
        launcher.instances.save(&instance)?;
    }
    Ok(instance)
}

#[tauri::command]
pub async fn my_shared(launcher: Of<'_>) -> Answer<Vec<Entry>> {
    Ok(launcher.modkitsu.my_shared().await?)
}

/// What a code stands for, to be shown before anything is installed.
#[derive(serde::Serialize)]
pub struct Offer {
    entry: Entry,
    contents: Contents,
    mine: bool,
}

#[tauri::command]
pub async fn shared(launcher: Of<'_>, code: String) -> Answer<Offer> {
    let (entry, contents, mine) = launcher.modkitsu.shared(code.trim()).await?;
    Ok(Offer {
        entry,
        contents,
        mine,
    })
}

/// Makes an instance of a code, or brings one that was made of it up to date.
#[tauri::command]
pub async fn adopt(launcher: Of<'_>, code: String, into: Option<String>) -> Answer<Instance> {
    if let Some(id) = &into {
        launcher.idle(id)?;
    }
    let progress = Arc::<Progress>::default();
    let work = async {
        let (entry, contents, mine) = launcher.modkitsu.shared(code.trim()).await?;
        let link = Link {
            id: entry.id,
            code: entry.code,
            revision: entry.revision,
            mine,
            files: Vec::new(),
        };
        Ok(launcher
            .instances
            .adopt(&launcher.sites, &contents, link, into.as_deref(), &progress)
            .await?)
    };
    let title = "Getting a shared instance".into();
    launcher.job(title, into.as_deref(), &progress, work).await
}
