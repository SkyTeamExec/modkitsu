<script lang="ts">
	import { page } from '$app/state';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Post from '#lib/components/Post.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
</script>

<Head
	title={data.title}
	about={data.summary}
	type="article"
	image={data.banner
		? { url: page.url.origin + data.banner, width: 1200, height: 630, alt: data.title }
		: undefined}
	data={{
		...{ '@type': 'BlogPosting', headline: data.title, description: data.summary },
		...{ datePublished: data.date, author: { '@type': 'Organization', name: 'ModKitsu' } }
	}}
/>

<div class="stack">
	<div><a class="button" href="/news"><Icon name="left" />All news</a></div>
	<div class="split">
		<article class="panel">
			{#if data.banner}<img src={data.banner} alt="" width="1200" height="630" />{/if}
			<div class="text">
				<header>
					<h1>{data.title}</h1>
					<p>{data.summary}</p>
					{#if data.date}<time class="muted" datetime={data.date}>{formatDate(data.date)}</time>
					{:else}<span class="muted">Draft</span>{/if}
				</header>
				<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
				<div class="prose">{@html data.body}</div>
			</div>
		</article>
		{#if data.more.length}
			<section class="stack" aria-labelledby="more">
				<h2 id="more">More news</h2>
				<ul>
					{#each data.more as post (post.slug)}<li><Post {post} level="h3" /></li>{/each}
				</ul>
			</section>
		{/if}
	</div>
</div>

<style>
	article {
		padding: 0;
		overflow: hidden;
	}
	img {
		display: block;
		width: 100%;
		height: auto;
	}
	.text {
		display: grid;
		gap: 1.75rem;
		padding: clamp(1.25rem, 4cqw, 2.5rem);
	}
	section h2 {
		font-size: 1.1875rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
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
