<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
</script>

<svelte:head>
	<title>{data.title} | ModKitsu</title>
	<meta name="description" content={data.summary} />
</svelte:head>

<article class="stack">
	<div><a class="button" href="/news"><Icon name="left" />All news</a></div>
	<header>
		<h1>{data.title}</h1>
		<p>{data.summary}</p>
		<time class="muted" datetime={data.date}>{formatDate(data.date)}</time>
	</header>
	<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
	<div class="prose panel">{@html data.body}</div>
</article>

<style>
	article {
		max-width: 52rem;
	}
	header {
		display: grid;
		gap: 0.75rem;
	}
	header p {
		font-size: 1.25rem;
		text-wrap: balance;
	}
</style>
