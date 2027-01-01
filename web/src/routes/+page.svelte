<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { page } from '$app/state';
	import Icon from '#lib/components/Icon.svelte';
	import Loading from '#lib/components/Loading.svelte';
	import Logo from '#lib/components/Logo.svelte';
	import { placesOf } from '#lib/globe/globe.ts';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Ranking from '#lib/components/Ranking.svelte';
	import type { Listed } from '#lib/server/projects.ts';
	import Hero from '#lib/components/story/Hero.svelte';
	import Pack, { pack } from '#lib/components/story/Pack.svelte';
	import Panel, { run } from '#lib/components/story/Panel.svelte';
	import Scan, { scan } from '#lib/components/story/Scan.svelte';
	import Scene from '#lib/components/story/Scene.svelte';
	import { TYPES, type ProjectType } from '#lib/content.ts';
	import { TONES, type Tone } from '#lib/iso.ts';
	import { settle } from '#lib/motion.ts';

	let { data } = $props();
	let places = $derived(placesOf(data.relays));
	let links = $derived(data.links.map(([from, to]) => ({ from: from!, to: to! })));
	let chosen = $state<string | null>(null);
	let working = $derived(data.relays.filter((r) => r.online).length);
	/** What the control panel does with a server, each under the icon that stands for it. */
	const panel = [
		['code', 'Console', 'Read what the server says and type commands while it runs.'],
		['folder', 'Files and settings', 'A file manager, and server.properties as a form.'],
		['mod', 'Mods and plugins', 'Add them from the catalog and update them in place.'],
		['history', 'Snapshots', 'Keep a copy of the world and go back to it.'],
		['people', 'Shared with friends', 'Invite people to help, each with what they may do.'],
		['globe', 'No open port', 'A relay carries players to your machine, voice chat included.']
	] as const;
	/** The block of each kind of content. */
	const tones: Record<ProjectType, Tone> = {
		mod: 'orange',
		plugin: 'moss',
		modpack: 'wood',
		resourcepack: 'slate',
		datapack: 'plum',
		shader: 'ochre'
	};
	const about: Record<ProjectType, string> = {
		mod: 'Change how the game plays, with Fabric, NeoForge, Forge or Quilt.',
		plugin: 'Add features to a server. Players join without installing anything.',
		modpack: 'Mods picked to be played together, down to the exact file.',
		resourcepack: 'New textures, sounds and fonts for the game you know.',
		datapack: 'New recipes, loot and worlds, without a mod loader.',
		shader: 'Light, water and shadows that look the way you like.'
	};
</script>

<Head
	title="ModKitsu: mods for Minecraft: Java Edition, and a control panel for your server"
	about="Find and publish mods, plugins and packs for Minecraft: Java Edition, and run your own server on your own machine from the browser."
	data={{
		'@graph': [
			{
				...{ '@type': 'WebSite', name: 'ModKitsu', url: `${page.url.origin}/` },
				potentialAction: {
					'@type': 'SearchAction',
					target: `${page.url.origin}/search?q={search_term_string}`,
					'query-input': 'required name=search_term_string'
				}
			},
			{
				...{ '@type': 'Organization', name: 'ModKitsu', url: `${page.url.origin}/` },
				...{ logo: `${page.url.origin}/icon-512.png`, sameAs: ['https://github.com/SkyTeamExec/modkitsu'] }
			}
		]
	}}
/>

{#snippet chart(title: string, about: string, href: string, items: Listed[] | null, week: boolean)}
	<div class="chart">
		<div class="row head">
			<div>
				<h2>{title}</h2>
				<p class="muted">{about}</p>
			</div>
			<a class="button" {href}>See all<span class="visually-hidden"> of {title}</span></a>
		</div>
		{#if items === null}
			<Notice><p>The list cannot be loaded right now. Try again in a few minutes.</p></Notice>
		{:else if items.length}
			<Ranking {items} {week} />
		{:else}
			<p class="muted">
				{week ? 'Nothing was downloaded this week yet.' : 'Nothing has been published yet.'}
			</p>
		{/if}
	</div>
{/snippet}

<div class="home">
	<Hero title="Mods and servers for Minecraft: Java Edition">
		<form action="/search" role="search">
			<Icon name="search" />
			<input
				type="search"
				name="q"
				maxlength="200"
				aria-label="Search projects"
				placeholder="Try “scary caves”"
			/>
			<button>Search</button>
		</form>
		<div class="row">
			<a class="button" href="/search">Explore mods</a>
			<a class="button primary" href="/servers"><Icon name="server" />Run a server</a>
		</div>
	</Hero>

	<section class="launcher" aria-labelledby="launcher">
		<!-- The icon the app has on a desktop. -->
		<span class="icon"><Logo /></span>
		<div>
			<h2 id="launcher">ModKitsu Launcher</h2>
			<p>
				Play what you find here and join your friends’ servers. Free and open source, for <strong>
					Windows
				</strong>, <strong>macOS</strong>
				and
				<strong>Linux</strong>.
			</p>
		</div>
		<a class="button primary" href="/launcher"><Icon name="download" />Download the launcher</a>
	</section>

	<Scene title="Run your server from your browser" build={run}>
		<p>
			Your server runs on your own Linux machine, and your worlds stay there. ModKitsu is the control panel:
			it tells the machine what to do.
		</p>
		<ol>
			<li>Add your machine as a node, with one command.</li>
			<li>Make a server with Paper, Fabric, Forge and more.</li>
			<li>Send your friends the link. The launcher installs its mods and joins.</li>
		</ol>
		<p class="row">
			<a class="button primary" href="/servers">Make a server</a>
			<a class="button" href="/status">See the relays</a>
		</p>
		{#snippet art()}<Panel />{/snippet}
	</Scene>

	{#if places.length}
		<section class="relays" aria-labelledby="relays">
			<div>
				<h2 id="relays">Play without opening a port</h2>
				<p>
					A relay carries players to your server, so your router stays as it is. Relays reach each other, and
					another one takes over when one is gone.
				</p>
				<p class="muted">
					{working} of {data.relays.length} relays working, in {places.length}
					{places.length === 1 ? 'country' : 'countries'}.
				</p>
				<a class="button" href="/status">See how they are doing</a>
			</div>
			<div class="panel">
				{#await import('#lib/globe/Globe.svelte')}
					<Loading />
				{:then { default: Globe }}
					<Globe {places} {links} bind:chosen />
				{:catch}
					<p>The globe could not be loaded. The status page lists every relay.</p>
				{/await}
			</div>
		</section>
	{/if}

	<section aria-labelledby="panel">
		<h2 id="panel">Everything your server needs, in one panel</h2>
		<ul class="panel does">
			{#each panel as [icon, name, text] (name)}
				<li>
					<Icon name={icon} />
					<div>
						<h3>{name}</h3>
						<p>{text}</p>
					</div>
				</li>
			{/each}
		</ul>
	</section>

	<section aria-labelledby="types">
		<h2 id="types">What are you looking for?</h2>
		<ul class="types" {@attach settle}>
			{#each Object.entries(TYPES) as [type, { many }] (type)}
				<li>
					<span
						class="block"
						style:--top={TONES[tones[type as ProjectType]][0]}
						style:--left={TONES[tones[type as ProjectType]][1]}
					>
						<Icon name={type as ProjectType} />
					</span>
					<div>
						<h3><a href="/search?type={type}">{many}</a></h3>
						<p>{about[type as ProjectType]}</p>
					</div>
				</li>
			{/each}
		</ul>
	</section>

	<section class="charts" aria-label="Charts">
		{@render chart('Top 10', 'Downloads of all time', '/charts?period=all', data.top, false)}
		{@render chart('Popular this week', 'Downloads of the last seven days', '/charts', data.week, true)}
	</section>

	<section aria-labelledby="recent">
		<div class="row head">
			<h2 id="recent">Recently updated</h2>
			{#if data.recent?.length}<a class="button" href="/search?sort=updated">All recent updates</a>{/if}
		</div>
		{#if data.recent === null}
			<Notice><p>The list cannot be loaded right now. Try again in a few minutes.</p></Notice>
		{:else if data.recent.length === 0}
			<p class="muted">Nothing has been published yet.</p>
		{:else}
			<ProjectList items={data.recent} cards />
		{/if}
	</section>

	<Scene title="Every file is scanned first" build={scan}>
		<p>
			Nothing can be downloaded before it has been checked for known malware, and for code that a mod has no
			business with, such as reading your saved sign-ins.
		</p>
		<p>
			A clean file is marked “No known threats found”. That is all a scan can tell, so we do not call any file
			100% safe.
		</p>
		<p><a class="button" href="/about">What happens to a file</a></p>
		{#snippet art()}<Scan />{/snippet}
	</Scene>

	<Scene title="Mods stack into a modpack" build={pack} flip>
		<p>
			A modpack names every mod it needs, down to the exact file, for one Minecraft version and one loader.
			Everybody who plays the pack plays with the same files.
		</p>
		<p><a class="button" href="/search?type=modpack">Browse modpacks</a></p>
		{#snippet art()}<Pack />{/snippet}
	</Scene>

	<section class="makers">
		<h2>Do you make mods?</h2>
		<p>Your work stays yours, under the license you choose. Teams, statistics and an API are included.</p>
		<a class="button primary" href="/creators">Publish them on ModKitsu</a>
	</section>
</div>

<style>
	.home {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: clamp(3rem, 7vw, 6rem);
	}
	form {
		position: relative;
		display: flex;
		width: min(38rem, 100%);
		font-size: 1.125rem;
	}
	form > :global(svg) {
		position: absolute;
		top: 1.2rem;
		left: 1.3rem;
		width: 1.35rem;
		height: 1.35rem;
		color: #655b55;
		pointer-events: none;
	}
	input {
		height: 3.75rem;
		padding: 0 7.5rem 0 3.4rem;
		border: 0;
		border-radius: 99rem;
		background: #fffaf5;
		color: #1d1917;
	}
	input::placeholder {
		color: #655b55;
	}
	form button {
		position: absolute;
		inset: 0.4rem 0.4rem 0.4rem auto;
		border-color: var(--act);
		background: var(--cap), var(--act);
		color: var(--on-act);
	}
	form button:hover {
		background: var(--cap), var(--act-hover);
	}
	@media (max-width: 30rem) {
		form {
			font-size: 1rem;
		}
		form > :global(svg) {
			left: 1rem;
		}
		input {
			padding-inline: 2.9rem 6.2rem;
		}
	}
	form {
		filter: drop-shadow(var(--shadow));
	}
	h2 {
		font-size: clamp(1.75rem, 1.2rem + 2vw, 2.75rem);
		letter-spacing: -0.035em;
	}
	.launcher {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1rem 1.5rem;
		padding: 1.5rem;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
	}
	.launcher h2 {
		font-size: 1.5rem;
	}
	.launcher p {
		margin: 0.25rem 0 0;
	}
	.launcher .icon {
		display: grid;
		flex: none;
		place-items: center;
		width: 5.5rem;
		height: 5.5rem;
		border-radius: 1.25rem;
		background: #15222b;
	}
	.launcher .icon :global(svg) {
		width: 4rem;
		height: 4rem;
	}
	.launcher > div {
		flex: 1 1 18rem;
	}
	section {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 1.75rem;
	}
	.relays {
		align-items: center;
		gap: 1.5rem 3rem;
	}
	.relays > div {
		display: grid;
		justify-items: start;
		gap: 1rem;
		margin: 0;
	}
	.relays > .panel {
		justify-items: stretch;
		padding: 1rem;
	}
	@media (min-width: 64rem) {
		.relays {
			grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
		}
	}
	.charts {
		gap: 2.5rem 1.5rem;
	}
	.chart {
		display: grid;
		align-content: start;
		gap: 1.25rem;
	}
	@media (min-width: 68rem) {
		.charts {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	.head {
		justify-content: space-between;
	}
	/* Six kinds: one, two or three beside each other, so that no row is left with a hole. */
	.types {
		display: grid;
		gap: 0.75rem;
		padding: 0;
		margin: 0;
		list-style: none;
	}
	.types li {
		position: relative;
		display: flex;
		align-items: flex-start;
		gap: 1rem;
		padding: 1.25rem;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
	}
	.types li:hover {
		border-color: var(--ink-2);
		background: var(--hover);
	}
	/* A block seen from the front, its top lit. The icon is drawn on a light plate to be read on any. */
	.block {
		display: grid;
		flex: none;
		place-items: end center;
		width: 3.5rem;
		height: 3.5rem;
		padding-bottom: 0.4rem;
		border-radius: 0.75rem;
		background: linear-gradient(var(--top) 30%, var(--left) 0);
	}
	.block :global(svg) {
		box-sizing: content-box;
		width: 1.4rem;
		height: 1.4rem;
		padding: 0.25rem;
		border-radius: 0.35rem;
		background: #fffaf5;
		color: #1d1917;
	}
	.types li p {
		margin: 0.25rem 0 0;
		color: var(--ink-2);
		font-size: var(--small);
	}
	.types h3 {
		font-size: 1.1875rem;
		font-weight: 500;
	}
	.types h3 a {
		color: inherit;
		text-decoration: none;
	}
	.types h3 a::after {
		content: '';
		position: absolute;
		inset: 0;
	}
	.types h3 a:focus-visible {
		outline: none;
	}
	.types h3 a:focus-visible::after {
		outline: var(--focus);
		outline-offset: -3px;
	}
	@media (min-width: 40rem) {
		.types {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
	}
	@media (min-width: 70rem) {
		.types {
			grid-template-columns: repeat(3, minmax(0, 1fr));
		}
	}
	ol {
		display: grid;
		gap: 0.5rem;
		margin: 0;
		padding-left: 1.25rem;
	}
	.does {
		display: grid;
		padding: 1.5rem;
		list-style: none;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr));
		gap: 2rem 1.5rem;
		overflow: visible;
		margin: 0;
	}
	.does li {
		display: flex;
		gap: 1rem;
		padding: 0;
		background: none;
		box-shadow: none;
	}
	.does li:hover {
		background: none;
	}
	.does li > :global(svg) {
		flex: none;
		width: 1.75rem;
		height: 1.75rem;
		margin: 0;
	}
	.does h3 {
		font-size: 1.0625rem;
		font-weight: 600;
	}
	.makers {
		justify-items: center;
		gap: 1rem;
		padding: clamp(2rem, 6vw, 5rem) 0 clamp(1rem, 3vw, 3rem);
		text-align: center;
	}
	.makers p {
		max-width: 34rem;
		color: var(--ink-2);
		font-size: 1.125rem;
	}
</style>
