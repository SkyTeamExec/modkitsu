<script lang="ts" generics="T">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import Pager from './Pager.svelte';
	// Pages of a list that came whole. `name` is its parameter in the address, so that several fit
	// on one page. The children get the items of the page that is open.
	let {
		items,
		name,
		label,
		size = 20,
		children
	}: { items: T[]; name: string; label: string; size?: number; children: Snippet<[T[]]> } = $props();
	let last = $derived(Math.max(1, Math.ceil(items.length / size)));
	let current = $derived(
		Math.min(last, Math.max(1, Math.trunc(Number(page.url.searchParams.get(name))) || 1))
	);
	const link = (n: number) => {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- gone when this returns
		const query = new URLSearchParams(page.url.searchParams.toString());
		if (n > 1) query.set(name, String(n));
		else query.delete(name);
		return page.url.pathname + (query.size ? `?${query}` : '');
	};
</script>

{@render children(items.slice((current - 1) * size, current * size))}
{#if last > 1}
	<!-- The list may be anywhere on the page: stay there. -->
	<div data-sveltekit-reset="false"><Pager {current} {last} {label} href={link} /></div>
{/if}
