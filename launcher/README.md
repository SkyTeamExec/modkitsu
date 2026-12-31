# ModKitsu Launcher

A desktop launcher for Minecraft: Java Edition, in Rust. It keeps instances apart, installs every version of the game
with Fabric, Quilt, Forge or NeoForge and the Java it needs, finds and updates content of ModKitsu, Modrinth and
CurseForge, imports and exports modpacks, and draws skins. What a ModKitsu account is for (projects, organizations,
library, inbox, settings) are the pages of the site itself, built into it: `ui/src/kit` stands in for SvelteKit and runs
the files of `../web/src/routes`. Only administration, moderation, linking other accounts and the download of one's own
data open the browser. It asks only ModKitsu, whose server asks the other two.

Playing needs a Microsoft account that owns Minecraft: Java Edition. The launcher asks Microsoft and Mojang for the
licence and does not start the game without it. Next to such an account it can also [play offline](#playing-offline).

Not an official Minecraft product. Not approved by or associated with Mojang or Microsoft.

    core/   what it does, without a window; all tests of behaviour are here
    app/    the Tauri window: which commands a page may call, and the installers
    ui/     the pages; colours, components and the pages about an account come from ../web/src

## Working on it

Needs [Rust](https://rustup.rs), [Bun](https://bun.sh) and what
[Tauri asks for](https://tauri.app/start/prerequisites/) on your system.

    cd ui && bun install
    bun run tauri dev      # the window, with changes shown at once
    bun run tauri dev --features demo         # Play starts Mojang's demo for whoever has no account
    bun run tauri build    # the installer for this system, in ../target/release/bundle

    cd .. && cargo test                       # needs openssl; add `-- --ignored` to ask Mojang for the real list
    cargo clippy --all-targets -- -D warnings
    cd ui && bun run check && bun run lint && bun run test

    http://localhost:5174/dev.html            # after `bun run dev`: the pages in a browser, with pretended data;
                                              # Discover asks modkitsu.com, or SITE=http://localhost:8080;
                                              # `?as=kitsune.mfa` owes a code, `?empty` is signed out,
                                              # `?lease=valid`, `soon`, `expired`, `account_mismatch` or
                                              # `invalid_signature` is the state of the offline name

On Windows without Rust, WSL (Ubuntu) builds the Windows installer into `launcher/target/wsl`, from the root of the repository:

    wsl bash scripts/launcher-wsl.sh setup    # once
    wsl bash scripts/launcher-wsl.sh          # add `--features demo` for Mojang's demo; `check` runs the tests

A page can only call the commands named in `app/build.rs` and allowed in `app/capabilities/main.json`. A page of the site
that asks the API for something new needs it in `ALLOWED` in `core/src/modkitsu.rs` too.

## In the tray

Closing the window leaves the launcher running as an icon beside the clock, and it goes there by itself
while a game is on, coming back when the game ends. Both can be switched off in Settings. The icon opens
the window and has **Quit**. Starting the launcher again only shows the one that runs.

On Linux this needs `libayatana-appindicator` (the `.deb` asks for it). A desktop that shows no tray icons
(GNOME without an extension) gets the window back by starting the launcher again.

## Game servers

**Servers** lists the public servers that run now, and a link `modkitsu://server/<code>` opens the page of any other.
**Play** makes an instance that belongs to that server alone, with its version, loader and mods, and brings it up to date
each time (`core/src/server.rs`). Mods that no site knows are named first, and nothing is downloaded until the person
trusts them. A server with `online-mode=true` refuses the offline name of ModKitsu before the game starts.

If the server is behind a relay, the launcher asks ModKitsu for a ticket and opens a door on `127.0.0.1` that leads there
for as long as the game runs (`core/src/relay.rs`). The door has the same port each time, so the server also stays in the
list of the game's own multiplayer menu; it answers there only while the launcher started the game. It enters at the fastest
relay, and goes on over another one when that is gone. Other programs on the computer can use that door meanwhile.

**Your servers** shows the servers and nodes of the account, with the pages of the site.

## Playing offline

For singleplayer, a LAN and servers with `online-mode=false`. One account of ModKitsu has exactly one offline name.
ModKitsu chooses it and signs a lease for it, which `core/src/offline.rs` checks when Play is pressed and again right
before the arguments of Java are made. The game does not start when

- no Microsoft account here was seen to own the game. A lease says who somebody is at ModKitsu, it is no licence;
- there is no lease, it ended (`now >= expires_at`), or the clock is more than five minutes before `issued_at`;
- it is of another account than the one signed in to ModKitsu, or nobody is signed in;
- the signature is not of `KEY` in `core/src/offline.rs`.

**Re-sync with ModKitsu** is the only way out, and the browser opens only when somebody has to sign in or owes a code.
The game gets the name, the UUID that Java Edition makes of it (version 3, MD5 of `OfflinePlayer:<name>`) and the word
`0` in place of a token, never one of Microsoft or Mojang. The one lease is in `offline-lease.json` beside the
settings. No page can name another player: `play` takes `id`, `mode` and `world` and refuses anything more.

What it asks of ModKitsu (`services/identity/offline.go`):

    POST /v1/me/offline-lease      Authorization: Bearer <token of the launcher>, scope player:write
    {"nonce": "<43 characters, base64url>"}

    200
    {
      "account_id": "<id of GET /v1/me>",
      "handle": "kitsune_fox",         3 to 16 of A-Z a-z 0-9 _, made of the user name, and follows it when it changes
      "epoch": 1,                      goes up when the handle changes; an older one is refused
      "issued_at": 1798400000,         seconds since 1970
      "expires_at": 1799004800,        a week later
      "nonce": "<the same>",
      "signature": "<base64 of 64 bytes>"
    }

The signature is Ed25519 over these lines, in UTF-8, joined by `\n` and without one at the end:

    modkitsu-offline-lease-v1
    <account_id>
    <handle>
    <epoch>
    <issued_at>
    <expires_at>
    <nonce>

The key is `OFFLINE_LEASE_KEY` in the environment of `identity` (`openssl rand -base64 32`); without it the server answers
503. `identity` logs its public half when it starts, and that is `KEY`. A new key needs a new launcher: the leases of the
old one end with it.

## Releasing it

`.github/workflows/launcher.yml` builds the installers for each release on GitHub and puts them beside it, with
`launcher.json`: <https://modkitsu.com/launcher> offers what it names, and launchers see there that they are old.
Names below are variables (V) and secrets (S) of the GitHub repository, under Settings, Secrets and variables, Actions.
All are optional.

| Name | What for | Without it |
| --- | --- | --- |
| `MODKITSU_MS_CLIENT_ID` (V) | Signing in with Microsoft | Nobody can play, so a release gets no installers |
| `TAURI_SIGNING_PRIVATE_KEY`, `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` (S) | Signs updates | The launcher says that there is a new version and opens the download page |
| `MODKITSU_UPDATE_PUBKEY` (V) | The launcher installs only updates of this key; `app/update.pub` holds the same for who builds it at home | The same |

- **Microsoft:** register an application in Microsoft Entra for personal accounts only, with the redirect address
  `http://localhost` of the platform "Mobile and desktop applications"; the one for signing in to the site will do. Then
  ask for the Minecraft API at <https://aka.ms/mce-reviewappid>; until that is granted, Mojang answers 403.
- **Updates:** `scripts/update-key.ps1` (run it yourself, once) makes both keys and stores all three names. Keep the private one safe: launchers that are
  out there accept no other. With them a launcher renews itself when it is opened, or by a button where that is
  switched off in its settings. One that is open hears of a release from ModKitsu within minutes, asks by itself every
  hour, and then only shows the button. One that somebody
  built (version 0.1.0) never replaces itself unasked. A new key belongs in `app/update.pub` too.
- Windows and macOS warn before they open an installer without a certificate, which costs money at both.
