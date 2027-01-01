// No console beside the window on Windows.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod commands;
mod discord;
mod local;
mod setup;
mod state;

use modkitsu_core::settings::{Settings, Theme};
use tauri::{
    AppHandle, Manager, WebviewUrl, WebviewWindowBuilder, WindowEvent, Wry,
    menu::{Menu, MenuItem},
    tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent},
    webview::PageLoadEvent,
};
use tauri_plugin_deep_link::DeepLinkExt;

use state::{Launcher, lock};

fn show(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.show();
        let _ = window.unminimize();
        let _ = window.set_focus();
    }
}

/// The icon beside the clock: the way back to a window that is away, and the way to really leave.
/// Linux tells of no clicks on it, so the menu has both.
fn tray(app: &tauri::App) -> tauri::Result<()> {
    let open = MenuItem::with_id(app, "open", "Open ModKitsu Launcher", true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "quit", "Quit", true, None::<&str>)?;
    let mut icon = TrayIconBuilder::new()
        .tooltip("ModKitsu Launcher")
        .menu(&Menu::with_items(app, &[&open, &quit])?)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, event| match event.id().as_ref() {
            "open" => show(app),
            "quit" => app.exit(0),
            _ => {}
        })
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                show(tray.app_handle());
            }
        });
    if let Some(picture) = app.default_window_icon() {
        icon = icon.icon(picture.clone());
    }
    icon.build(app)?;
    Ok(())
}

/// Whether it is a page of this program.
fn ours(url: &tauri::Url) -> bool {
    url.scheme() == "tauri" || matches!(url.host_str(), Some("tauri.localhost" | "localhost"))
}

type Window<'a> = WebviewWindowBuilder<'a, Wry, AppHandle>;

/// The page draws the title bar (ui/src/Bar.svelte), so that it has the colours of the rest.
#[cfg(not(target_os = "macos"))]
fn frame(window: Window) -> Window {
    window.decorations(false)
}
/// People find the three buttons of a Mac where they always are: over the page.
#[cfg(target_os = "macos")]
fn frame(window: Window) -> Window {
    window
        .title_bar_style(tauri::TitleBarStyle::Overlay)
        .hidden_title(true)
}

/// The one place that makes it: on a Mac each `generate_context!` puts the same symbol into the program.
fn context() -> tauri::Context {
    tauri::generate_context!()
}

fn main() {
    let args: Vec<_> = std::env::args_os().skip(1).collect();
    if let [flag, installer, folder] = &args[..]
        && flag == "--setup"
    {
        return setup::run(installer.into(), folder.into());
    }
    tauri::Builder::default()
        // Two launchers would write the same files. Also hands over the links that were opened.
        .plugin(tauri_plugin_single_instance::init(|app, _, _| show(app)))
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .invoke_handler(commands::all())
        .setup(|app| {
            let dir = app.path().app_data_dir()?;
            let settings = Settings::load(&dir);
            // In the address, so that the first paint already has it.
            let page = match settings.theme {
                Theme::System => "index.html",
                Theme::Light => "index.html?theme=light",
                Theme::Dark => "index.html?theme=dark",
            };
            app.manage(Launcher::new(dir, settings)?);
            // The page decides what a link means, and asks before it changes anything.
            let handle = app.handle().clone();
            let keep = move |urls: Vec<tauri::Url>| {
                let link = urls.last().map(ToString::to_string);
                *lock(&handle.state::<Launcher>().link) = link;
                show(&handle);
            };
            if let Some(urls) = app.deep_link().get_current()? {
                keep(urls);
            }
            app.deep_link().on_open_url(move |event| keep(event.urls()));
            let handle = app.handle();
            tray(app)?;
            tauri::async_runtime::spawn(commands::keep_appearing(handle.clone()));
            frame(WebviewWindowBuilder::new(
                handle,
                "main",
                WebviewUrl::App(page.into()),
            ))
            .title("ModKitsu Launcher")
            .inner_size(1280.0, 800.0)
            .prevent_overflow()
            .min_inner_size(640.0, 480.0)
            .center()
            // Else the pages would never hear of a file that is dropped on them.
            .disable_drag_drop_handler()
            // Shown once there is something to see.
            .visible(false)
            // Pages of others belong in the browser.
            .on_navigation(ours)
            .on_page_load(|window, page| {
                if page.event() == PageLoadEvent::Finished {
                    let _ = window.show();
                }
            })
            .build()?;
            Ok(())
        })
        .on_window_event(|window, event| {
            if let WindowEvent::CloseRequested { api, .. } = event
                && lock(&window.state::<Launcher>().settings).tray
            {
                api.prevent_close();
                let _ = window.hide();
            }
        })
        .build(context())
        .expect("the launcher could not start")
        .run(|_app, _event| {
            // A click on the icon in the Dock.
            #[cfg(target_os = "macos")]
            if let tauri::RunEvent::Reopen { .. } = _event {
                show(_app);
            }
        });
}
