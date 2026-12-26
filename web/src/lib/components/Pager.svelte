<script lang="ts">
	import { numbers } from '#lib/pages.ts';
	import { glide } from '#lib/motion.ts';
	import Icon from './Icon.svelte';
	let {
		current,
		last,
		href,
		label = 'Pages'
	}: { current: number; last: number; href: (n: number) => string; label?: string } = $props();
	const slide = glide();
</script>

<nav aria-label={label}>
	{#if current > 1}
		<a class="button step" rel="prev" href={href(current - 1)} aria-label="Previous page">
			<Icon name="left" /><span>Previous</span>
		</a>
	{/if}
	<ol>
		{#each numbers(current, last) as n, i (n ?? `gap ${i}`)}
			<li>
				{#if n}
					<a
						class="button"
						href={href(n)}
						aria-label="Page {n}"
						aria-current={n === current ? 'page' : undefined}
					>
						{#if n === current}<span class="here" {@attach slide}></span>{/if}{n}
					</a>
				{:else}<span class="gap" aria-hidden="true">…</span>{/if}
			</li>
		{/each}
	</ol>
	{#if current < last}
		<a class="button step" rel="next" href={href(current + 1)} aria-label="Next page">
			<span>Next</span><Icon name="right" />
		</a>
	{/if}
</nav>

<style>
	nav,
	ol {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: center;
		gap: 0.4rem;
	}
	nav {
		gap: 0.75rem;
		padding-top: 0.5rem;
	}
	ol {
		padding: 0.25rem;
		border: 1px solid var(--line);
		border-radius: 1rem;
		background: var(--surface);
		list-style: none;
	}
	ol .button {
		position: relative;
		isolation: isolate;
		min-width: 2.5rem;
		min-height: 2.5rem;
		padding: 0 0.6rem;
		border: 0;
		border-radius: 0.75rem;
		font-variant-numeric: tabular-nums;
	}
	[aria-current] {
		color: var(--on-accent);
	}
	.here {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 0.75rem;
		background: var(--accent);
		transform-origin: 0 0;
	}
	.gap {
		display: inline-block;
		min-width: 1.5rem;
		color: var(--ink-2);
		text-align: center;
	}
	@media (max-width: 36rem) {
		.step span {
			display: none;
		}
		ol,
		nav {
			gap: 0.15rem;
		}
		ol .button {
			min-width: 2.25rem;
		}
	}
</style>
