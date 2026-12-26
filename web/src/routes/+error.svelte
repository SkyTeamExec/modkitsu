<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { page } from '$app/state';
	import Fox from '#lib/components/Fox.svelte';
	import { poll } from '#lib/poll.ts';

	const texts: Record<number, [title: string, text: string]> = {
		404: [
			'This page is not here',
			'The address may be wrong, or the project was renamed, hidden or deleted.'
		],
		429: ['Too many requests', 'You are going faster than we allow. Wait a minute, then reload the page.'],
		503: ['ModKitsu is not answering', 'A service behind this page is down. Try again in a few minutes.']
	};
	let [title, text] = $derived(
		texts[page.status] ?? [
			'Something went wrong',
			'The page could not be made. Try again, or go back to search.'
		]
	);
	// These pass, and a page that follows a scan should go on by itself.
	let passing = $derived(page.status === 429 || page.status === 503);
	$effect(() => {
		if (passing) return poll(15_000);
	});
</script>

<Head {title} />

<div class="stack">
	<Fox pose="lost" />
	<h1>{title}</h1>
	<p>{text}</p>
	{#if passing}<p class="needs-js">This page also tries again by itself.</p>{/if}
	<p class="muted">Error {page.status}</p>
	<p><a class="button primary" href="/search">Explore mods</a></p>
</div>
