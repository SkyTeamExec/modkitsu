<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data } = $props();
</script>

<svelte:head>
	<title>News | ModKitsu</title>
	<meta name="description" content="What is new on ModKitsu, told by the people who make it." />
</svelte:head>

<div class="stack page">
	<div class="row head">
		<h1>News</h1>
		<a class="button" href="/changelog"><Icon name="calendar" />Changelog</a>
	</div>
	<Parts items={data.posts} name="page" size={10} label="Pages of news">
		{#snippet children(shown)}
			<ul>
				{#each shown as p (p.slug)}
					<li class="panel">
						<time class="muted" datetime={p.date}>{formatDate(p.date)}</time>
						<h2><a href="/news/{p.slug}">{p.title}</a></h2>
						<p>{p.summary}</p>
					</li>
				{/each}
			</ul>
		{/snippet}
	</Parts>
</div>

<style>
	.page {
		max-width: 52rem;
	}
	.head {
		justify-content: space-between;
	}
	ul {
		display: grid;
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li {
		position: relative;
		display: grid;
		gap: 0.4rem;
		transition: border-color 0.15s;
	}
	/* The newest one is what people come for. */
	li:first-child {
		padding-block: 2.25rem;
	}
	li:first-child h2 {
		font-size: clamp(1.5rem, 5cqw, 2.25rem);
	}
	li:hover {
		border-color: var(--line-strong);
	}
	time {
		font-size: var(--small);
	}
	a:not(.button) {
		color: inherit;
		text-decoration: none;
	}
	/* The whole panel leads there. */
	li a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: var(--radius-lg);
	}
	li a:focus-visible {
		outline: none;
	}
	li a:focus-visible::after {
		outline: var(--focus);
		outline-offset: 2px;
	}
</style>
