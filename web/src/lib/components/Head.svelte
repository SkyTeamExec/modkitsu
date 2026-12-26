<script lang="ts">
	import { page } from '$app/state';
	import { canonical, jsonLd, SITE, type Card } from '#lib/seo.ts';
	// What a browser tab, a search engine and a shared link show of a page.
	type Props = {
		title: string;
		/** A page without one is not meant to be found: it is somebody's own, or a form. */
		about?: string;
		index?: boolean;
		type?: 'website' | 'article' | 'profile';
		image?: Card | null;
		/** Structured data (schema.org). */
		data?: object;
	};
	let { title, about, index = !!about, type = 'website', image, data }: Props = $props();
	let full = $derived(title.startsWith(`${SITE}:`) ? title : `${title} | ${SITE}`);
	let address = $derived(canonical(page.url));
	let card = $derived(
		image ?? {
			...{ url: `${page.url.origin}/og.png`, width: 1200, height: 630 },
			alt: 'The ModKitsu fox carrying a crate over green hills'
		}
	);
</script>

<svelte:head>
	<title>{full}</title>
	{#if about}<meta name="description" content={about} />{/if}
	{#if index}
		<link rel="canonical" href={address} />
	{:else}
		<meta name="robots" content="noindex" />
	{/if}
	<meta property="og:site_name" content={SITE} />
	<meta property="og:locale" content="en_US" />
	<meta property="og:type" content={type} />
	<meta property="og:title" content={title} />
	{#if about}<meta property="og:description" content={about} />{/if}
	<meta property="og:url" content={address} />
	<meta property="og:image" content={card.url} />
	<meta property="og:image:width" content={String(card.width)} />
	<meta property="og:image:height" content={String(card.height)} />
	<meta property="og:image:alt" content={card.alt} />
	<meta name="twitter:card" content={card.width > card.height ? 'summary_large_image' : 'summary'} />
	<!-- eslint-disable-next-line svelte/no-at-html-tags -- escaped in lib/seo.ts -->
	{#if data}{@html jsonLd({ '@context': 'https://schema.org', ...data })}{/if}
</svelte:head>
