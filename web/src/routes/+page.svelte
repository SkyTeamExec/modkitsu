<script lang="ts">
	import Fox from '#lib/components/Fox.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';

	let { data } = $props();
</script>

<svelte:head>
	<title>ModKitsu: mods, plugins and packs for Minecraft: Java Edition</title>
	<meta
		name="description"
		content="Find, download and publish mods, plugins, modpacks, resource packs and data packs for Minecraft: Java Edition."
	/>
</svelte:head>

<div class="stack">
	<section>
		<h1>Find mods, plugins and packs for Minecraft: Java Edition</h1>
		<div class="box">
			<div class="fox"><Fox pose="peek" /></div>
			<form action="/search" role="search">
				<input
					type="search"
					name="q"
					maxlength="200"
					aria-label="Search projects"
					placeholder="A name, or what it should do: “make caves scarier”"
				/>
				<button>Search</button>
			</form>
		</div>
		<p>
			<a class="button primary" href="/search">Explore mods</a>
		</p>
	</section>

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
	</section>
</div>

<style>
	section:first-child {
		padding-block: 1rem 2rem;
	}
	h1 {
		max-width: 22ch;
		font-size: clamp(1.75rem, 1.2rem + 2.4vw, 2.75rem);
	}
	.box {
		max-width: 44rem;
		margin-block: 0.5rem 1rem;
	}
	/* Its paws rest on the edge of the search box. */
	.fox {
		display: grid;
		justify-content: end;
		padding-inline-end: 7.5rem;
	}
	form {
		display: flex;
		gap: 0.5rem;
	}
	input,
	form button {
		height: 3rem;
		font-size: 1rem;
	}
</style>
