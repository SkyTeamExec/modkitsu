<script lang="ts">
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import World from './World.svelte';
	let { title, children }: { title: string; children: Snippet } = $props();
</script>

<section>
	<World season={page.data.season} />
	<div class="words">
		<h1>{title}</h1>
		{@render children()}
	</div>
</section>

<style>
	section {
		position: relative;
		isolation: isolate;
		display: grid;
		align-content: center;
		min-height: clamp(32rem, 78vh, 46rem);
		/* Out of the column of the page, up to a sliver from the edges of the window. */
		margin-inline: calc(50% - 50cqw + 0.5rem);
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.5rem;
		background: var(--cap), var(--air);
	}
	/* The words stand on a wash of the page's own ground, so they read by day and by night. */
	section::after {
		content: '';
		position: absolute;
		z-index: -1;
		inset: 0;
		background: linear-gradient(
			100deg,
			color-mix(in oklab, var(--ground) 88%, transparent) 25%,
			transparent 72%
		);
		pointer-events: none;
	}
	.words {
		display: grid;
		justify-items: start;
		gap: 1.25rem;
		max-width: 40rem;
		padding: 2.5rem clamp(1.25rem, 4vw, 3.5rem);
	}
	h1 {
		max-width: 15ch;
		font-size: clamp(2.5rem, 1.2rem + 4.6vw, 5rem);
		font-weight: 800;
		letter-spacing: -0.045em;
		line-height: 1;
	}
	.words > :global(*) {
		animation: rise 0.7s cubic-bezier(0.16, 1, 0.3, 1) backwards;
	}
	.words > :global(:nth-child(2)) {
		animation-delay: 90ms;
	}
	.words > :global(:nth-child(3)) {
		animation-delay: 180ms;
	}
	@keyframes rise {
		from {
			opacity: 0;
			transform: translateY(1.25rem);
		}
	}
	@media (max-width: 40rem) {
		section {
			align-content: start;
			min-height: 38rem;
		}
		section::after {
			background: linear-gradient(color-mix(in oklab, var(--ground) 88%, transparent) 35%, transparent 65%);
		}
	}
</style>
