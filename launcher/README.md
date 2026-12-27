# ModKitsu Launcher

A desktop launcher for Minecraft: Java Edition, in Rust. It keeps instances apart, installs every version of the game
with Fabric, Quilt, Forge or NeoForge and the Java it needs, finds and updates content of ModKitsu, Modrinth and
CurseForge, imports and exports modpacks, and draws skins. What a ModKitsu account is for (projects, organizations,
library, inbox, settings) are the pages of the site itself, built into it: `ui/src/kit` stands in for SvelteKit and runs
the files of `../web/src/routes`. Only administration, moderation, linking other accounts and the download of one's own
data open the browser. It asks only ModKitsu, whose server asks the other two. The plan and what was measured: [stage 21](../docs/plans/stage-21-launcher.md).

Playing needs a Microsoft account that owns Minecraft: Java Edition. The launcher asks Microsoft and Mojang for the
licence and does not start the game without it. Next to such an account it can also play offline, on one's own, on a
LAN or on servers that check nobody, with a name that ModKitsu gives out so that nobody else there has it. Its UUID is
the one the game makes of the name (version 3), never one of Mojang's, and no token of Microsoft goes with it.

Not an official Minecraft product. Not approved by or associated with Mojang or Microsoft.

    core/   what it does, without a window; all tests of behaviour are here
    app/    the Tauri window: which commands a page may call, and the installers
    ui/     the pages; colours, components and the pages about an account come from ../web/src

## Working on it

Needs [Rust](https://rustup.rs), [Bun](https://bun.sh) and what
[Tauri asks for](https://tauri.app/start/prerequisites/) on your system.

    cd ui && bun install
    bun run tauri dev      # the window, with changes shown at once
    bun run tauri build    # the installer for this system, in ../target/release/bundle

    cd .. && cargo test                       # add `-- --ignored` to ask Mojang for the real list
    cargo clippy --all-targets -- -D warnings
    cd ui && bun run check && bun run lint && bun run test

    http://localhost:5174/dev.html            # after `bun run dev`: the pages in a browser, with pretended data;
                                              # Discover asks modkitsu.my.id, or SITE=http://localhost:8080;
                                              # `?as=kitsune.mfa` owes a code, `?empty` is signed out

A page can only call the commands named in `app/build.rs` and allowed in `app/capabilities/main.json`. A page of the site
that asks the API for something new needs it in `ALLOWED` in `core/src/modkitsu.rs` too.

## Releasing it

`.github/workflows/launcher.yml` builds the installers for each release on GitHub and puts them beside it, with
`launcher.json`: <https://modkitsu.my.id/launcher> offers what it names, and launchers see there that they are old.
Names below are variables (V) and secrets (S) of the GitHub repository, under Settings, Secrets and variables, Actions.
All are optional.

| Name | What for | Without it |
| --- | --- | --- |
| `MODKITSU_MS_CLIENT_ID` (V) | Signing in with Microsoft | Nobody can play, so a release gets no installers |
| `TAURI_SIGNING_PRIVATE_KEY`, `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` (S) | Signs updates | The launcher says that there is a new version and opens the download page |
| `MODKITSU_UPDATE_PUBKEY` (V) | The launcher installs only updates of this key | The same |

- **Microsoft:** register an application in Microsoft Entra for personal accounts only, with the redirect address
  `http://localhost` of the platform "Mobile and desktop applications"; the one for signing in to the site will do. Then
  ask for the Minecraft API at <https://aka.ms/mce-reviewappid>; until that is granted, Mojang answers 403.
- **Updates:** `bun run tauri signer generate` in `ui/` makes both keys. Keep the private one safe: launchers that are
  out there accept no other.
- Windows and macOS warn before they open an installer without a certificate, which costs money at both.
