<script lang="ts">
	import Notice from '#lib/components/Notice.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Find, { find } from '#lib/components/story/Find.svelte';
	import Intro from '#lib/components/story/Intro.svelte';
	import Pack, { pack } from '#lib/components/story/Pack.svelte';
	import Play, { open } from '#lib/components/story/Play.svelte';
	import Scan, { scan } from '#lib/components/story/Scan.svelte';
	import Scene from '#lib/components/story/Scene.svelte';

	let { data } = $props();
</script>

<svelte:head>
	<title>ModKitsu: mods, plugins and packs for Minecraft: Java Edition</title>
	<meta
		name="description"
		content="Find, download and publish mods, plugins, modpacks, resource packs and data packs for Minecraft: Java Edition."
	/>
</svelte:head>

<Intro title="Find mods, plugins and packs for Minecraft: Java Edition" build={find}>
	<p>Somewhere in the pile is the one you want. Search by name, or say what it should do.</p>
	<form action="/search" role="search">
		<input
			type="search"
			name="q"
			maxlength="200"
			aria-label="Search projects"
			placeholder="Try “make caves scarier”"
		/>
		<button>Search</button>
	</form>
	<a class="button primary" href="/search">Explore mods</a>
	{#snippet art()}<Find />{/snippet}
</Intro>

<Scene title="Every file is scanned first" build={scan}>
	<p>
		Nothing can be downloaded before it has been checked for known malware, and for code that a mod has no
		business with, such as reading your saved sign-ins.
	</p>
	<p>
		A clean file is marked “No known threats found”. That is all a scan can tell, so we do not call any file
		100% safe.
	</p>
	<p><a href="/about">What happens to a file</a></p>
	{#snippet art()}<Scan />{/snippet}
</Scene>

<Scene title="Mods stack into a modpack" build={pack}>
	<p>
		A modpack names every mod it needs, down to the exact file, for one Minecraft version and one loader.
		Everybody who plays the pack plays with the same files.
	</p>
	<p><a href="/search?type=modpack">Browse modpacks</a></p>
	{#snippet art()}<Pack />{/snippet}
</Scene>

<Scene title="Open it on your server and play together" build={open}>
	<p>
		Every version says whether it runs on the server, on the players’ computers or on both. Set it up, invite
		your friends and lift the lid.
	</p>
	<p>ModKitsu does not host game servers: you bring your own.</p>
	<p><a href="/search?type=plugin">Browse plugins for servers</a></p>
	{#snippet art()}<Play />{/snippet}
</Scene>

<section class="stack">
	<h2>Recently updated</h2>
	{#if data.recent === null}
		<Notice><p>The list cannot be loaded right now. Try again in a few minutes.</p></Notice>
	{:else if data.recent.length === 0}
		<p class="muted">Nothing has been published yet.</p>
	{:else}
		<ProjectList items={data.recent} />
		<p><a href="/search?sort=updated">All recent updates</a></p>
	{/if}
	<p>Do you make mods? <a href="/creators">Publish them on ModKitsu</a></p>
</section>

<style>
	form {
		display: flex;
		gap: 0.5rem;
		width: 100%;
	}
	input,
	form button {
		height: 3rem;
		font-size: 1rem;
	}
</style>
