## 2027-01-02

### Added

- An “Update now” button on the page of a node, and a switch for updating its agent automatically.

### Changed

- Updating the agent of a node no longer touches players who come through a relay: what carries them runs on its own. The first update to this version still reconnects them once.
- The relay and the agent have version numbers of their own, such as v0.17.0.

## 2027-01-01

### Added

- Administrators write the [news](/news) on the site: drafts, posts for a later day and a picture for each.
- The [status page](/status) shows the relays on a globe.
- Bring instances over from Prism Launcher, MultiMC, CurseForge and GDLauncher.
- Duplicate an instance, sort instances into groups, and make a shortcut on the desktop that starts one.
- Keep a mod in its version, so that “Update all” leaves it alone.
- The launcher keeps a restore point before mods are updated, and helps to find the mod that crashes the game by switching off half of them at a time.
- A gallery of the screenshots of an instance.
- The check of a log offers to add what is missing.
- Your Discord profile can say that you play, and on Linux an instance can run with GameMode and MangoHud.
- Share an instance with a short code. Whoever copied it is told when you send changes, and you find it on your other computers.
- “Install” on the page of a project opens it in the launcher.
- Play together in your own world: open it to LAN, give your friends the code, and they come in through a relay, without a port being opened. They need Microsoft accounts and count against the players of your plan.
- Friends in the launcher: add each other by user name, and, if you switch it on, see who plays what and join their world.
- [Share a log](/logs/new) from the website, of the game or of a server, also straight from a server's console.
- [Make a modpack](/modpacks/new) in the browser: choose mods, what they need is added, clashes are told.
- A webhook, in the [notification settings](/settings/notifications): crashes and silent nodes are also sent to a Discord or Slack channel.
- A [status page](/status): whether the parts of ModKitsu and the relays are up.
- Snapshots of a server can also be copied to your own S3 or R2 bucket, set up in a file on the node. The keys stay on your machine. Nodes get this with the next version of the agent.
- Drop files on the launcher: mods, resource packs, shaders and worlds on an instance, a modpack on Home, a picture on the options of an instance, and skins on Skins, also on the site. Each file goes where its content belongs.
- The launcher finds out where a mod is from that was put into the folder by hand, on ModKitsu, Modrinth and CurseForge, so that it gets updates too.
- Logs in the launcher have the colours of the server console, a search, filters for errors, warnings and info, and a check that says what went wrong and what to do.
- Share a log with a link. Tokens, addresses and the name in your folders are left out, and the log is deleted after three months. Yours are in the library, under Shared logs.
- Discover in the launcher shows projects as a grid or as a list, and remembers which.
- The list of relays says which version each one runs.

### Changed

- A new first picture on the home page, built of blocks, that changes with the season, and the home page now also tells how to run your own server.
- Every place on the site that asks for a file is now a box to drop it on, or to press and choose it.
- The figure that wears a skin is alive by itself: it breathes, looks at the pointer, waves, stretches, and hops when another skin is chosen. A new cape is shown from behind first. Whoever asked their device for less motion sees it stand still.
- A season that an administrator turns on shows at once, on open pages and in the launcher.
- A compass stands for Explore and Discover.

### Fixed

- Making a new invitation link for a server now asks first.
- Skins and the game account can be refreshed in the installed launcher.
- The Members page of a server opens in the launcher, and Ask to join works there.
- Simple Voice Chat also moves to the port of its server when the machine starts the server by itself. It counts from the next restart of the server.

## 2026-12-31

### Added

- Mods that only the game of a player uses, such as those that make it run faster, can be added to a server. They lie in a folder of their own, `client-mods`, which the server does not load, and everybody who joins with the launcher gets them.
- Simple Voice Chat and Plasmo Voice work on servers behind a relay.
- Copy the keys of one instance of the launcher to another, also those of mods.
- Flags on servers and nodes show the country they are in.
- The overview of a server shows who is playing.
- Ask to join a private server from its page. Its owner lets you in, or says no, under Members.
- Agents update themselves to versions that ModKitsu signed. Those from before today need one update by hand.
- The page of a node says when its agent is old, and how to update it. The machine stays the node it was, and its servers keep running.
- A list of public game servers that run now, each with a page of its own: mods, players, uptime, country, and links to its Discord and site.
- Invitations: a link or code that shows a server, public or not.
- The launcher joins a server with an instance made for it alone, installs its mods, and warns before it downloads one that no site knows.
- Every setting of `server.properties` on a page, with words for what each does.
- Memory, processor and disk that a server is given are taken from its node, so the next one can only have what is left.
- Whoever signs in with a new provider is asked whether to link the account that has the same confirmed email address.
- A planet of blocks shows where the relays are, and flags stand beside countries.

### Changed

- The page of a server stays short however many players and mods it has. All of them open in a window with a search, and more than twelve players are named.
- Pages and the launcher show changes by themselves, over one connection that is made for many people at once.
- The launcher hears of a new version while it is open.
- Search results change at once, without moving.
- The name for playing offline follows your user name.

### Fixed

- The website finds the servers that others made public. Before, it showed none of them.
- A server on a node that went away is shown as offline, not as running.
- What Discover has loaded no longer fades while more comes, and the next part is there sooner.
- The number of players on a relay is counted in whole people.

## 2026-12-30

### Added

- ModKitsu has a new address: modkitsu.com. The old one leads there.
- Skins: see yours move (walk, run, wave, jump, dance, sit), search skins that people made public at MineSkin, and share one of yours with a link.
- The skin of an account and of any player by name, in 3D, for Java and Bedrock Edition.
- Documentation on the website, and where to download the launcher.
- The launcher stays in the tray when its window is closed, steps aside while you play, and never runs twice.
- Ctrl+K finds pages and projects in the launcher too.

### Changed

- Discover puts no site first by itself: ModKitsu, Modrinth and CurseForge are ranked by the same rule.
- Home and the instances of the launcher have a new look, with a picture of their own for each instance.

### Fixed

- The photo of a Microsoft account shows in the launcher.
- A right click in the launcher no longer opens the menu of a browser.

## 2026-12-29

### Added

- Mojang now allows the launcher to sign people in with their Microsoft account, to play.
- A new mascot, who dresses for the season. She walks along the bottom of the site and the launcher, runs while something loads, and can be picked up with the cursor. Send her home with the button in the sidebar, or in the settings of the launcher.
- Pages and lists of the launcher move in gently, unless your system asks for less motion.
- Each season has things of its own in the landscape: a beach in summer, snowmen in snow, lanterns, a picnic, pumpkins.
- The mascot has new everyday clothes, and clothes of her own for every season.
- A season for the Lunar New Year, with lanterns and plum trees.
- A Halloween season, with carved pumpkins, bare trees and bats.
- A New Year season, with fireworks and confetti, and one for Ramadan and Eid al-Fitr, with a crescent,
  lanterns and dates.
- Seasons for Earth Day, the birthday of Minecraft and the birthday of ModKitsu.
- Steve and Alex among your skins, twice as many free skins, and a search for them.

### Fixed

- Choosing the cape of ModKitsu wears it. It added another copy each time.
- Cancel in the skin editor goes back to the skin you were changing.
- Lines and dots no longer float around a skin in 3D.

## 2026-12-27

### Added

- ModKitsu Launcher, for Windows, macOS and Linux: set up Minecraft: Java Edition with what you find here, at Modrinth and at CurseForge.
- Skins: draw one on a player in 3D, or upload it, and show it on your profile.
- Skins of others that are free to use, to wear as they are or to begin from.
- Your user name keeps the capitals you write it with. Nobody else can have it, also not with other capitals.
- A cape of ModKitsu, to wear over your skin on your profile.
- Your user name stays yours for 30 days after you change it, and you can change it once a week.
- The launcher filters by site, version, loader and category, and shows the description, pictures, links and changelogs of a project.
- The launcher opens your library, projects, inbox and settings in a window of its own, signed in with your ModKitsu account.
- Choose between Java Edition and Bedrock Edition in the launcher, and wear Steve or Alex.
- See where you are signed in, and sign out one device or all others, in the security settings.
- Collections: keep projects together with the bookmark, and share them with a link or on your profile.
- The number of followers, on projects and in every list.
- Shaders, as a type of their own.
- Filters that suit what you look for: resolutions for resource packs, performance for shaders, platforms for plugins. They show how many projects each choice gives, and can leave things out.
- Find the projects that build on another one.
- The page of a version shows what changed, what it runs on, and how to use it in a Gradle build.
- Descriptions and changelogs show images. They come through our server, so that no other site learns who reads a page.
- A banner for each post in the news.
- Make a project in an organization right away, instead of moving it there afterwards.

### Changed

- Following a project is a heart; the bookmark is for collections.
- Cards and rows show the author, the loaders, the downloads, the followers and the last update.
- New pages for your projects, the inbox, the revenue and the settings.
- Administrators change lists, roles and settlements in dialogs, and see more about each person.
- The menu of a project follows the order in which you fill it in, and managing one starts with its details.
- Folded parts of a description look like something you can open.
- Copying from Modrinth shows your projects there as cards, with their pictures, downloads and followers.
- Managing an organization has pages for details, projects and members, and roles change in a dialog.
- Your projects show the same cards as the rest of the site.
- New pages for the news and for the withdrawals that administrators send.
- On a phone, tables, rankings, tabs and forms fit the screen, and the fox is smaller and hides while you type.

### Fixed

- On a phone, the page behind an open menu or dialog stays where it is.
- The launcher shows the icons of projects from ModKitsu.
- Pictures you upload lose what the camera wrote into them, such as where a photo was taken.
- Our measurements of the site no longer include the address and browser of visitors.
- Text and icons in pills and buttons stand exactly in the middle.
- The keyboard gets past the filters to the results with one key.

## 2026-12-26

### Added

- The revenue page shows what you can withdraw now, what follows on which day and what is on its way, with a page for all transactions.
- Withdrawals: choose a method, an amount and where it goes. They open once a payment method is set up.
- The Download button asks for your Minecraft version and loader, and skips what has only one answer.
- Pages show news by themselves, without a reload.
- Delete a project you own.
- Copy the ID of a project.
- Moderators can try a file before it is published. That does not count as a download.
- Copy the projects you own at Modrinth, with their versions and files, and sign in with Modrinth. They are published after the scan, without waiting for a review.
- Submit all drafts of a project at once.
- Link several sign-in providers to one account.
- Sign in with Google, GitLab, Microsoft and Steam, next to GitHub and Discord.
- A picture and a public profile for every account.
- Charts of the most downloaded and trending projects.
- Quick search with Ctrl and K.
- News, this changelog, and more legal pages.
- Installing with Docker Compose, also behind Dokploy.
- Sample data for working on the web app without any server.
- Categories for projects, up to three of them featured, and a filter for them in the search.
- Content disclosures: what people should know before they download.
- Organizations, which own projects together.
- A project shows what it needs and which projects build on it.
- Four seasons, snow at Christmas among them, that dress the whole site and the fox. Administrators turn them on and off, or let the date do it.
- Administrators manage the lists of loaders, Minecraft versions, categories and disclosures.
- Notifications by email, to the address that is confirmed where you sign in. Sign in once more to turn them on.
- A logo of our own, and links to ModKitsu that show a picture and a summary where they are shared.

### Changed

- Moderators review a project once, with one version to try, in place of the first three versions of a creator. They can also ask for changes.
- Simpler pages for moderators: what to look at, what to test, and what each answer does.
- A new project cannot take the address of a project at Modrinth, so that its owner can copy it here.
- New design in light and dark, with a sidebar that folds.
- Search takes any number of versions, loaders and sides, and goes on as you scroll.
- New pages for projects, your projects, revenue, the inbox and the settings.
- Long lists have numbered pages.
- Loaders have icons, and long filters open in a small box that scrolls.

### Fixed

- A menu that was opened a second time flashed before it unrolled.
- Leaving a page while a long filter was opening no longer causes an error.
- Going back while a page was still opening could leave the wrong page on the screen.

## 2026-12-25

### Added

- Accounts with GitHub and Discord, two-factor sign-in and API tokens.
- Projects with teams, versions, pictures and dependencies.
- A malware scan of every file before anybody can download it.
- Moderation with reasons, reports, and appeals that a different moderator decides.
- Search by name and by meaning, with filters for version and loader.
- Following, comments, invitations and an inbox.
- Statistics for each project, and a ledger that can divide ad revenue. No ads run yet and payouts are off.
- A setup for Kubernetes, with backups, dashboards and alerts.
