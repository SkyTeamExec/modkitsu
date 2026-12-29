//! The installer for Windows as people see it. The one that Tauri makes (NSIS) unpacks this program first and
//! starts it with `--setup <installer> <folder>`; this window then runs that installer silently, once somebody
//! has accepted the rules. See installer.nsh. Updates come without any of it: they were accepted before.

use std::{
    path::{Path, PathBuf},
    process::Command,
};

use serde::Serialize;
use tauri::{AppHandle, Manager, State, WebviewUrl, WebviewWindowBuilder, webview::PageLoadEvent};
use tauri_plugin_dialog::DialogExt;

use crate::state::{Answer, Problem};

const NAME: &str = "ModKitsu Launcher";

struct Setup {
    installer: PathBuf,
    folder: PathBuf,
}

#[derive(Serialize)]
struct About {
    version: String,
    folder: PathBuf,
    /// It is there already, so this replaces it.
    there: bool,
}

fn program(folder: &Path) -> PathBuf {
    folder.join("modkitsu-launcher.exe")
}

/// Uninstalling empties the folder, so it is never one that holds something else.
fn own(folder: PathBuf) -> PathBuf {
    if folder.ends_with(NAME) {
        folder
    } else {
        folder.join(NAME)
    }
}

/// The installer reads the rest of its line as the folder, without quotes around it.
fn fits(folder: &Path) -> bool {
    folder.is_absolute()
        && folder
            .to_str()
            .is_some_and(|f| !f.contains(['"', '\n', '\r', '\0']))
}

#[tauri::command]
fn setup_about(app: AppHandle, setup: State<Setup>) -> About {
    About {
        version: app.package_info().version.to_string(),
        there: program(&setup.folder).exists(),
        folder: setup.folder.clone(),
    }
}

#[tauri::command(async)]
fn setup_folder(app: AppHandle) -> Option<PathBuf> {
    let chosen = app.dialog().file().blocking_pick_folder()?;
    chosen.into_path().ok().map(own)
}

#[tauri::command(async)]
fn setup_install(
    app: AppHandle,
    setup: State<Setup>,
    folder: PathBuf,
    accepted: bool,
    desktop: bool,
) -> Answer<()> {
    if !accepted {
        return Err(Problem("Accept the rules first.".into()));
    }
    if !fits(&folder) {
        return Err(Problem("Choose another folder.".into()));
    }
    let link = app.path().desktop_dir()?.join(format!("{NAME}.lnk"));
    let keep = desktop || link.exists();
    let mut installer = Command::new(&setup.installer);
    installer.arg("/S");
    #[cfg(windows)]
    std::os::windows::process::CommandExt::raw_arg(&mut installer, format!("/D={}", folder.display()));
    let ended = installer.status()?;
    if !ended.success() || !program(&folder).exists() {
        return Err(Problem(
            "Windows did not let the launcher be installed there. Close it if it is open, or choose another folder."
                .into(),
        ));
    }
    if !keep {
        // A shortcut too many is no reason to fail.
        let _ = std::fs::remove_file(link);
    }
    Ok(())
}

#[tauri::command]
fn setup_open(app: AppHandle, folder: PathBuf) -> Answer<()> {
    Command::new(program(&folder)).current_dir(&folder).spawn()?;
    app.exit(0);
    Ok(())
}

pub fn run(installer: PathBuf, folder: PathBuf) {
    let built = tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .manage(Setup { installer, folder })
        .invoke_handler(tauri::generate_handler![
            setup_about,
            setup_folder,
            setup_install,
            setup_open
        ])
        .setup(|app| {
            let page = WebviewUrl::App("index.html?setup".into());
            crate::frame(WebviewWindowBuilder::new(app.handle(), "setup", page))
                .title("Install ModKitsu Launcher")
                .inner_size(860.0, 540.0)
                .resizable(false)
                .maximizable(false)
                .center()
                .visible(false)
                .on_navigation(crate::ours)
                .on_page_load(|window, page| {
                    if page.event() == PageLoadEvent::Finished {
                        let _ = window.show();
                        let _ = window.set_focus();
                    }
                })
                .build()?;
            Ok(())
        })
        .run(crate::context());
    if built.is_err() {
        // The installer then shows its own pages, which ask for the same.
        std::process::exit(1);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_folder_holds_only_the_launcher() {
        let folder = std::env::temp_dir();
        let own_one = own(folder.clone());
        assert!(own_one.ends_with(NAME));
        assert_eq!(own(own_one.clone()), own_one);
        assert!(fits(&own_one));
        assert!(!fits(&folder.join("a\" /R")));
        assert!(!fits(Path::new("games")));
    }
}
