<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import { formatBytes } from '#lib/content.ts';
	import { fox } from '#lib/skin/skin.ts';
	import SkinView from '#lib/skin/SkinView.svelte';

	let { data } = $props();
	const systems = [
		['windows', 'Windows', 'Windows 10 and 11, 64-bit'],
		['mac', 'macOS', 'Apple silicon and Intel'],
		['linux', 'Linux', 'AppImage, runs on most distributions'],
		['deb', 'Debian and Ubuntu', 'A .deb package']
	] as const;
	const releases = 'https://github.com/SkyTeamExec/modkitsu/releases';
	let files = $derived(
		systems.flatMap(([id, name, what]) => {
			const file = data.release?.files[id];
			return file ? [{ id, name, what, ...file }] : [];
		})
	);
	let own = $derived(files.find((f) => f.id === data.system));
	const points: [string, string][] = [
		[
			'Every version of the game',
			'Releases, snapshots, betas and alphas, with Fabric, Quilt, Forge or NeoForge. The right Java comes along.'
		],
		[
			'Instances that stay apart',
			'Each has its own mods, worlds and settings. Try a pack without touching the world you care about.'
		],
		[
			'Content from ModKitsu, Modrinth and CurseForge',
			'Search, install with everything it needs, and update in one go. Modpacks import and export.'
		],
		[
			'Your skin, drawn here',
			'Paint on the player in 3D, on this site or in the launcher, and wear it in the game with one press.'
		]
	];
</script>

<Head
	title="Launcher"
	about="A small, free launcher for Minecraft: Java Edition. Instances, mod loaders, content from ModKitsu, Modrinth and CurseForge, and your own skins."
/>

<div class="page">
	<section class="first">
		<div class="stack">
			<h1>Play what you find here</h1>
			<p class="lead">
				ModKitsu Launcher sets up Minecraft: Java Edition with your mods and packs. It is small, open source
				and shows no ads.
			</p>
			{#if own}
				<p>
					<a class="button primary" href={own.url}><Icon name="download" />Download for {own.name}</a>
				</p>
				<p class="muted">Version {data.release!.version}, {formatBytes(own.size)}. {own.what}.</p>
			{:else if files.length}
				<p><a class="button primary" href="#downloads">Choose your system</a></p>
			{:else}
				<Notice>
					<p>
						There is no finished version to download yet. <a href={releases}>Releases on GitHub</a> will have the
						first one.
					</p>
				</Notice>
			{/if}
			<p class="muted">
				You need to own Minecraft: Java Edition and sign in with your Microsoft account to play. On Windows it
				also opens Bedrock Edition.
			</p>
			<!-- Take this away once Mojang has granted the Minecraft API. -->
			<Notice>
				<p>
					Playing has to wait a little: Mojang has yet to allow this launcher to sign people in. Until then
					you can already set up instances, mods and skins.
				</p>
			</Notice>
		</div>
		<div class="art">
			<SkinView pixels={fox()} slim={false} label="The fox skin of ModKitsu" />
			<p class="muted">Drag to turn it</p>
		</div>
	</section>

	<section class="stack">
		<h2>What it does</h2>
		<dl>
			{#each points as [name, text] (name)}
				<div>
					<dt>{name}</dt>
					<dd>{text}</dd>
				</div>
			{/each}
		</dl>
	</section>

	{#if files.length}
		<section class="stack" id="downloads">
			<h2>Downloads</h2>
			<ul class="panel">
				{#each files as file (file.id)}
					<li>
						<div>
							<h3>{file.name}</h3>
							<p class="muted">{file.what}, {formatBytes(file.size)}</p>
							<details>
								<summary>SHA-256</summary>
								<code>{file.sha256}</code>
							</details>
						</div>
						<a class="button" href={file.url} aria-label="Download for {file.name}">
							<Icon name="download" />Download
						</a>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
</div>

<style>
	.page {
		display: grid;
		gap: clamp(3rem, 7vw, 5rem);
	}
	.first {
		display: grid;
		align-items: center;
		gap: 2rem 3rem;
	}
	h1 {
		font-size: clamp(2.25rem, 1.4rem + 3.4vw, 4rem);
		letter-spacing: -0.04em;
		line-height: 1.02;
	}
	.lead {
		max-width: 36rem;
		font-size: 1.125rem;
	}
	.first .muted {
		max-width: 36rem;
	}
	.art {
		--tall: clamp(20rem, 60svh, 32rem);
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
		text-align: center;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: 1.75rem 3rem;
	}
	dt {
		margin-bottom: 0.3rem;
		font-size: 1.125rem;
		font-weight: 600;
	}
	dd {
		color: var(--ink-2);
	}
	ul {
		padding-block: 0;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		padding-block: 1rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	h3 {
		font-size: 1rem;
	}
	code {
		overflow-wrap: anywhere;
	}
	@media (min-width: 60rem) {
		.first {
			grid-template-columns: 1.1fr 1fr;
		}
	}
</style>
