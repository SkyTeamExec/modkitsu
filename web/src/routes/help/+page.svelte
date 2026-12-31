<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	const topics: [string, [string, string][]][] = [
		[
			'Finding and installing',
			[
				[
					'How do I install a mod?',
					'Install the loader the mod was made for, such as Fabric or NeoForge, for your version of Minecraft. Then put the downloaded .jar file into the "mods" folder of your game. The download page asks for your version and loader, so that you get a file that fits.'
				],
				[
					'How do I install a plugin?',
					'Plugins go into the "plugins" folder of a server that runs Paper or Spigot. Restart the server afterwards. Players do not need to install anything.'
				],
				[
					'How do I install a modpack, resource pack or data pack?',
					'Open an .mrpack file with a launcher that can import modpacks. A resource pack goes into the "resourcepacks" folder as it is, a data pack into the "datapacks" folder of a world.'
				],
				[
					'It says another project is required. What do I do?',
					'Download that one too and put it beside the first. The Dependencies tab of a project lists what it needs.'
				],
				[
					'Do I need an account?',
					'Not for searching and downloading. You need one to follow projects, comment, report or publish.'
				]
			]
		],
		[
			'Safety',
			[
				[
					'Are the files safe?',
					'Every file is scanned before it can be downloaded, and a person reviews every new project. No scan can prove that a file is safe, so download only what you need, from creators you trust.'
				],
				[
					'I found something bad. How do I report it?',
					'Open the project, press the button with three dots and choose Report. A moderator reads it and decides.'
				],
				[
					'How can I check that I got the right file?',
					'The download page shows the SHA-512 fingerprint of each file. Compare it with the one your computer calculates.'
				]
			]
		],
		[
			'Game servers',
			[
				[
					'How do I play on a server from the list?',
					'Press Play. That opens ModKitsu Launcher, which makes an instance for this server alone, installs the mods it needs and joins. Without the launcher you are led to its download.'
				],
				[
					'What does "Microsoft only" mean?',
					'The server asks Mojang who you are (online-mode is on), so the offline name of your ModKitsu account cannot join. Choose your Microsoft account in the launcher.'
				],
				[
					'The launcher warns me about mods. What should I do?',
					'Those files were put on the server by hand and are at none of ModKitsu, Modrinth and CurseForge, so nobody checked them. A mod can do anything on your computer that you can. Go on only if you trust the owner of the server.'
				],
				[
					'How do I put my server on the list?',
					'Open your server, then Public page: give it a title and a description and make it public. It is listed while it runs. A private server is not listed; its invitation shows the page, and only people you let in can join.'
				],
				[
					'How do I join a private server?',
					'Open its invitation, sign in and press Ask to join. The owner finds you under Members and accepts or declines. You get a notification when you are let in.'
				],
				[
					'How do I give players mods that the server itself does not need?',
					'Open your server, then Mods, and add them as any other. A mod that only works in the game of a player is put into the folder client-mods, which the server does not load. You can also put files there yourself under Files. Whoever joins with ModKitsu Launcher gets them.'
				],
				[
					'Does voice chat work?',
					'Yes, with Simple Voice Chat and Plasmo Voice. Behind a relay there is nothing to set up: restart the server once after you add the mod. Without a relay the firewall of the machine must let the port of the server through for UDP too.'
				],
				[
					'Why do I join from the launcher, not from the menu of the game?',
					'Servers behind a relay have no address of their own. The launcher opens the way to them when it starts the game, and the server is then in the menu of its instance too.'
				]
			]
		],
		[
			'Your account',
			[
				[
					'How do I change my name or picture?',
					'In Settings, under Account. Others see your display name if you have one, and your user name otherwise.'
				],
				[
					'What happens to my old user name when I change it?',
					'It is kept for you for 30 days, so nobody can pretend to be you. After that anybody can take it. You can change your name once a week, and go back to the old one at any time.'
				],
				[
					'How do I change my skin?',
					'In Settings, under Skins, draw one or upload a PNG. It shows on your profile, with the cape you choose there. Choose the skin in the launcher to wear it in Minecraft: Java Edition.'
				],
				[
					'Can I use several ways to sign in for one account?',
					'Yes. In Settings, under Linked accounts, you can add one account of each provider. If you sign in with a new one whose confirmed email address your account has already, you are asked whether to link the two. Two accounts cannot be merged later.'
				],
				[
					'How do I turn on two-factor sign-in?',
					'In Settings, under Security. You need an app that shows six-digit codes. Moderators and administrators must use it.'
				],
				[
					'How do I delete my account?',
					'In Settings, at the end of the Account page. Your projects stay online, so make somebody else an owner first.'
				]
			]
		],
		[
			'Publishing',
			[
				[
					'Why is my project not public?',
					'A moderator reviews each project once, with a version to try. Add a version, submit it, and the project becomes public with the approval. If something has to change, its page says what.'
				],
				[
					'My version was rejected. What now?',
					'The page of the version says why. Upload a corrected one as a new version, or appeal; another moderator decides about the appeal.'
				],
				[
					'Why can I not use an address that is free here?',
					'A project at Modrinth has it. If that is yours, copy it from Modrinth and keep the address; otherwise choose another one.'
				],
				[
					'How do I delete a project?',
					'Its owners can, at the end of the Details page. It cannot be undone, and the address becomes free for others.'
				],
				[
					'Can I replace a published file?',
					'No. Publish a new version instead, so that everybody can rely on what they downloaded.'
				]
			]
		]
	];
</script>

<Head title="Help" about="Installing mods, staying safe, managing your account and publishing on ModKitsu." />

<div class="stack narrow">
	<h1>Help</h1>
	{#each topics as [topic, questions] (topic)}
		<section class="stack">
			<h2>{topic}</h2>
			<div class="panel">
				{#each questions as [question, answer] (question)}
					<details name="help">
						<summary>{question}</summary>
						<p>{answer}</p>
					</details>
				{/each}
			</div>
		</section>
	{/each}
</div>

<style>
	section {
		gap: 0.75rem;
		margin-top: 0.75rem;
	}
	.panel {
		padding-block: 0.25rem;
	}
	details + details {
		border-top: 1px solid var(--line);
	}
	summary {
		padding-block: 0.9rem;
		font-weight: 500;
	}
	p {
		padding-bottom: 1.1rem;
		color: var(--ink-2);
	}
</style>
