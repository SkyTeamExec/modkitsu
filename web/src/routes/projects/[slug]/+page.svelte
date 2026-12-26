<script lang="ts">
	import ProjectList from '#lib/components/ProjectList.svelte';

	let { data } = $props();
	let p = $derived(data.project);
</script>

<svelte:head>
	<title>{p.title} | ModKitsu</title>
	<meta name="description" content={p.summary} />
</svelte:head>

<div class="stack">
	<section class="panel">
		<h2 class="visually-hidden">Description</h2>
		{#if data.body}
			<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
			<div class="prose">{@html data.body}</div>
		{:else}
			<p class="muted">The team has not written a description yet.</p>
		{/if}
	</section>

	{#if data.similar.length}
		<section class="stack similar">
			<h2>Similar projects</h2>
			<ProjectList items={data.similar} cards />
		</section>
	{/if}
</div>

<style>
	.similar {
		gap: 0.9rem;
	}
	@media (min-width: 48rem) {
		.panel {
			padding: 1.75rem 2rem;
		}
	}
</style>
