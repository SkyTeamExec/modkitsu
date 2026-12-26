<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { page } from '$app/state';
	import { TYPES } from '#lib/content.ts';
	import { canonical } from '#lib/seo.ts';
	import ProjectList from '#lib/components/ProjectList.svelte';

	let { data } = $props();
	let p = $derived(data.project);
	let kind = $derived(TYPES[p.type].one.toLowerCase());
	let facts = $derived({
		...{ '@type': 'SoftwareApplication', name: p.title, description: p.summary },
		...{ applicationCategory: 'GameApplication', applicationSubCategory: `Minecraft ${kind}` },
		...{ operatingSystem: 'Windows, macOS, Linux', url: canonical(page.url), image: data.card?.url },
		dateModified: p.updated_at,
		author: data.organization
			? { '@type': 'Organization', name: data.organization.name }
			: data.authors.map(({ name }) => ({ '@type': 'Person', name })),
		offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' }
	});
</script>

<Head
	title="{p.title}: Minecraft {kind}"
	about={p.summary}
	index={p.visibility === 'public'}
	image={data.card}
	data={facts}
/>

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
