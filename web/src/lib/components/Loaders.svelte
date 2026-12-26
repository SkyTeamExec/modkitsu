<script lang="ts">
	import { loader } from '#lib/tags.ts';
	import Mark from './Mark.svelte';
	// Loaders with their icons; with `keep` only the first of them and how many more there are.
	let { ids, keep = ids.length }: { ids: string[]; keep?: number } = $props();
	let rest = $derived(ids.length - keep);
</script>

<span>
	{#each ids.slice(0, keep) as id (id)}
		{let found = $derived(loader(id))}
		<span><Mark svg={found?.icon ?? ''} />{found?.name ?? id}</span>
	{/each}
	{#if rest > 0}<span class="muted">+{rest}</span>{/if}
</span>

<style>
	span {
		display: inline-flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.1rem 0.75rem;
	}
	span span {
		flex-wrap: nowrap;
		gap: 0.35rem;
	}
</style>
