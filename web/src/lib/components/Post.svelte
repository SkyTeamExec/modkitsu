<script lang="ts">
	import { formatDate } from '#lib/content.ts';
	import Banner from './Banner.svelte';
	// One post of the news in a list. Without a picture of its own a landscape is drawn from its address.
	type Item = { slug: string; date: string | null; title: string; summary: string; banner: string };
	let { post, lead = false, level = 'h2' }: { post: Item; lead?: boolean; level?: 'h2' | 'h3' } = $props();
</script>

<article class={['panel', { lead }]}>
	{#if post.banner}
		<img
			src={post.banner}
			alt=""
			width="1200"
			height="630"
			loading={lead ? 'eager' : 'lazy'}
			decoding="async"
		/>
	{:else}
		<span class="drawn"><Banner seed={post.slug} /></span>
	{/if}
	<div>
		{#if post.date}<time class="muted" datetime={post.date}>{formatDate(post.date)}</time>{/if}
		<svelte:element this={level} class="title"><a href="/news/{post.slug}">{post.title}</a></svelte:element>
		<p>{post.summary}</p>
	</div>
</article>

<style>
	article {
		position: relative;
		display: grid;
		grid-template-rows: auto 1fr;
		height: 100%;
		padding: 0;
		overflow: hidden;
		transition: border-color 0.15s;
	}
	article:hover {
		border-color: var(--line-strong);
	}
	img {
		display: block;
		width: 100%;
		height: auto;
	}
	.drawn {
		display: block;
		overflow: hidden;
		aspect-ratio: 1200 / 630;
	}
	div {
		display: grid;
		align-content: start;
		gap: 0.4rem;
		padding: 1.1rem 1.25rem 1.4rem;
	}
	time {
		font-size: var(--small);
	}
	.title {
		font-size: 1.1875rem;
		text-wrap: balance;
	}
	p {
		color: var(--ink-2);
	}
	/* The newest one is what people come for. */
	@container (min-width: 48rem) {
		.lead {
			grid-template: auto / minmax(0, 1.35fr) minmax(0, 1fr);
			align-items: center;
		}
		.lead div {
			gap: 0.75rem;
			padding: 1.5rem 2rem;
		}
		.lead .title {
			font-size: clamp(1.6rem, 3.4cqw, 2.4rem);
		}
	}
	a {
		color: inherit;
		text-decoration: none;
	}
	/* The whole panel leads there. */
	a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: var(--radius-lg);
	}
	a:focus-visible {
		outline: none;
	}
	a:focus-visible::after {
		outline: var(--focus);
		outline-offset: -4px;
	}
</style>
