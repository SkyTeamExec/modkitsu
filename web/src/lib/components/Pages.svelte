<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { visit } from '#lib/pages.ts';
	import Pager from './Pager.svelte';
	// `next` is the cursor of the next page, if there is one. Before script runs, and for somebody
	// who came into the middle of a list, there are only the first page and the next.
	let { next }: { next: string | null } = $props();
	let cursor = $derived(page.url.searchParams.get('cursor') ?? '');
	let ready = $state(false);
	onMount(() => void (ready = true));
	let seen = $derived(ready ? visit(page.url, next) : []);
	const link = (to: string) => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- gone when this returns
		const query = new URLSearchParams(page.url.searchParams.toString());
		if (to) query.set('cursor', to);
		else query.delete('cursor');
		return page.url.pathname + (query.size ? `?${query}` : '');
	};
</script>

{#if cursor || next}
	{#if seen.length > 1 && seen.includes(cursor)}
		<Pager current={seen.indexOf(cursor) + 1} last={seen.length} href={(n) => link(seen[n - 1]!)} />
	{:else}
		<nav class="row" aria-label="Pages">
			{#if cursor}<a class="button" href={link('')}>First page</a>{/if}
			{#if next}<a class="button" rel="next" href={link(next)}>Next page</a>{/if}
		</nav>
	{/if}
{/if}

<style>
	nav {
		justify-content: center;
	}
</style>
