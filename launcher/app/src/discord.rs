//! Tells Discord what is being played, over the pipe that its program opens on this computer. Without the id
//! of an application of ours, given when the launcher is built, nothing is told.

use std::{
    io::{Read, Write},
    sync::mpsc::{self, Sender},
};

use serde_json::json;

const APP: Option<&str> = option_env!("MODKITSU_DISCORD_APP_ID");

/// Whether this build can tell Discord anything.
pub fn possible() -> bool {
    APP.is_some_and(|id| !id.is_empty())
}

#[cfg(windows)]
fn connect() -> Option<std::fs::File> {
    (0..10).find_map(|n| {
        std::fs::OpenOptions::new()
            .read(true)
            .write(true)
            .open(format!(r"\\.\pipe\discord-ipc-{n}"))
            .ok()
    })
}

#[cfg(unix)]
fn connect() -> Option<std::os::unix::net::UnixStream> {
    let dir = ["XDG_RUNTIME_DIR", "TMPDIR"]
        .iter()
        .find_map(std::env::var_os)
        .unwrap_or_else(|| "/tmp".into());
    (0..10).find_map(|n| {
        std::os::unix::net::UnixStream::connect(std::path::Path::new(&dir).join(format!("discord-ipc-{n}")))
            .ok()
    })
}

/// One message: what it is, how long it is, and the JSON itself.
fn frame(op: u32, body: &serde_json::Value) -> Vec<u8> {
    let body = body.to_string();
    let mut out = op.to_le_bytes().to_vec();
    out.extend((body.len() as u32).to_le_bytes());
    out.extend(body.as_bytes());
    out
}

/// Reads one answer, so that Discord is not left with a full pipe.
fn hear(pipe: &mut impl Read) -> std::io::Result<()> {
    let mut head = [0; 8];
    pipe.read_exact(&mut head)?;
    let length = u32::from_le_bytes([head[4], head[5], head[6], head[7]]).min(1 << 20);
    std::io::copy(&mut pipe.take(length.into()), &mut std::io::sink())?;
    Ok(())
}

/// Shows it for as long as what is returned is kept. Does nothing where there is no Discord.
pub fn show(details: String, since: u64) -> Option<Sender<()>> {
    let app = APP.filter(|id| !id.is_empty())?;
    let (keep, gone) = mpsc::channel::<()>();
    std::thread::spawn(move || {
        let _: Option<()> = (|| {
            let mut pipe = connect()?;
            pipe.write_all(&frame(0, &json!({"v": 1, "client_id": app})))
                .ok()?;
            hear(&mut pipe).ok()?;
            let activity = json!({"details": details, "timestamps": {"start": since}});
            let told = json!({"cmd": "SET_ACTIVITY", "nonce": "1", "args": {"pid": std::process::id(), "activity": activity}});
            pipe.write_all(&frame(1, &told)).ok()?;
            hear(&mut pipe).ok()?;
            // Ends when the other end is dropped. Closing the pipe takes the status away.
            let _ = gone.recv();
            None
        })();
    });
    Some(keep)
}
