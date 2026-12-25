<script lang="ts">
	import { page } from '$app/state';
	import Fox from '#lib/components/Fox.svelte';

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
</script>

<svelte:head><title>{title} | ModKitsu</title></svelte:head>

<div class="stack">
	<Fox pose="lost" />
	<h1>{title}</h1>
	<p>{text}</p>
	<p class="muted">Error {page.status}</p>
	<p><a class="button primary" href="/search">Explore mods</a></p>
</div>
