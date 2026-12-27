//! The pages of ModKitsu in a window of the launcher. That window may ask the launcher for nothing, since no
//! capability names it, and shows no other site: it has no address bar that would tell people where they are.

use std::sync::atomic::Ordering::Relaxed;

use tauri::{
    AppHandle, Manager, Url, WebviewUrl, WebviewWindowBuilder,
    webview::{Cookie, NewWindowResponse},
};

use modkitsu_core::modkitsu as core;

use crate::{
    commands::{browse, enter},
    state::{Answer, Launcher, Problem, lock},
};

const LABEL: &str = "site";

#[derive(Debug, PartialEq, Eq)]
enum Place {
    /// A page of the site.
    Here,
    /// Signing in, which belongs in the browser: there people see whom they give a password.
    SignIn,
    /// A link into the launcher itself.
    Launcher,
    Elsewhere,
}

fn place(url: &Url, site: &str) -> Place {
    match url.scheme() {
        "modkitsu" => Place::Launcher,
        "about" => Place::Here,
        _ if Url::parse(site).is_ok_and(|s| s.origin() == url.origin()) => {
            if url.path().starts_with("/v1/auth/") {
                Place::SignIn
            } else {
                Place::Here
            }
        }
        _ => Place::Elsewhere,
    }
}

/// Whether the window itself goes there.
fn goes(app: &AppHandle, url: &Url) -> bool {
    let launcher = app.state::<Launcher>();
    match place(url, &launcher.modkitsu.site) {
        Place::Here => return true,
        Place::Launcher => {
            *lock(&launcher.link) = Some(url.to_string());
            crate::show(app);
        }
        Place::SignIn => {
            let app = app.clone();
            tauri::async_runtime::spawn(async move {
                // Cancelled or refused: the page they came from is still there.
                if enter(&app).await.is_ok() {
                    app.state::<Launcher>().signed.store(true, Relaxed);
                    let _ = open(&app, "/");
                }
            });
        }
        Place::Elsewhere => drop(browse(app, url.as_str())),
    }
    false
}

pub fn open(app: &AppHandle, path: &str) -> Answer<()> {
    let site = Url::parse(&app.state::<Launcher>().modkitsu.site)?;
    let url = site.join(path)?;
    if url.origin() != site.origin() {
        return Err(Problem("This is no page of ModKitsu.".into()));
    }
    if let Some(window) = app.get_webview_window(LABEL) {
        window.navigate(url)?;
        window.unminimize()?;
        window.set_focus()?;
        return Ok(());
    }
    let (at, new) = (app.clone(), app.clone());
    WebviewWindowBuilder::new(app, LABEL, WebviewUrl::External(url))
        .title("ModKitsu")
        .inner_size(1180.0, 780.0)
        .min_inner_size(420.0, 480.0)
        .center()
        .on_navigation(move |url| goes(&at, url))
        // What a link would open in a tab of its own.
        .on_new_window(move |url, _| {
            if goes(&new, &url) {
                let app = new.clone();
                // Not from in here: the window waits for this answer.
                tauri::async_runtime::spawn(async move { open(&app, url.as_str()) });
            }
            NewWindowResponse::Deny
        })
        .build()?;
    Ok(())
}

fn cookie(site: &str, name: &str, value: String) -> Answer<Cookie<'static>> {
    let host = Url::parse(site)?.host_str().unwrap_or_default().to_owned();
    Ok(Cookie::build((name.to_owned(), value))
        .domain(host)
        .path("/")
        .secure(true)
        .http_only(true)
        .same_site(tauri::webview::cookie::SameSite::Lax)
        .max_age(tauri::webview::cookie::time::Duration::days(30))
        .build())
}

/// All windows share their cookies, so the main one can keep them for this one.
pub fn remember(app: &AppHandle, session: String) -> Answer<()> {
    let site = &app.state::<Launcher>().modkitsu.site;
    if let Some(main) = app.get_webview_window("main") {
        main.set_cookie(cookie(site, core::SESSION, session)?)?;
    }
    Ok(())
}

/// Takes the session out of the windows and says which it was.
pub fn forget(app: &AppHandle) -> Answer<Option<String>> {
    let site = &app.state::<Launcher>().modkitsu.site;
    if let Some(window) = app.get_webview_window(LABEL) {
        window.close()?;
    }
    let Some(main) = app.get_webview_window("main") else {
        return Ok(None);
    };
    let all = main.cookies_for_url(Url::parse(site)?)?;
    let Some(session) = all.into_iter().find(|c| c.name() == core::SESSION) else {
        return Ok(None);
    };
    main.delete_cookie(cookie(site, core::SESSION, session.value().to_owned())?)?;
    Ok(Some(session.value().to_owned()))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_our_pages_are_shown_without_an_address() {
        for (url, want) in [
            ("https://modkitsu.my.id/library", Place::Here),
            ("https://modkitsu.my.id/signin?next=/", Place::Here),
            ("https://modkitsu.my.id/v1/auth/github/start", Place::SignIn),
            ("https://modkitsu.my.id.evil.example/", Place::Elsewhere),
            ("https://modkitsu.my.id@evil.example/", Place::Elsewhere),
            ("http://modkitsu.my.id/", Place::Elsewhere),
            ("https://modkitsu.my.id:8443/", Place::Elsewhere),
            ("https://github.com/login", Place::Elsewhere),
            ("file:///c:/windows", Place::Elsewhere),
            ("modkitsu://project/fox", Place::Launcher),
        ] {
            assert_eq!(
                place(&Url::parse(url).unwrap(), "https://modkitsu.my.id"),
                want,
                "{url}"
            );
        }
    }
}
