<script lang="ts">
	import { glide } from '#lib/motion.ts';
	// A few ways to look at the same thing, side by side.
	type Props = { label: string; options: [href: string, text: string, current: boolean][] };
	let { label, options }: Props = $props();
	const slide = glide();
</script>

<nav aria-label={label}>
	{#each options as [href, text, current] (text)}
		<a {href} aria-current={current ? 'true' : undefined} data-sveltekit-reset="false">
			{#if current}<span {@attach slide}></span>{/if}{text}
		</a>
	{/each}
</nav>

<style>
	nav {
		display: flex;
		padding: 0.25rem;
		border: 1px solid var(--line);
		border-radius: 0.9rem;
		background: var(--panel);
	}
	a {
		position: relative;
		isolation: isolate;
		display: grid;
		place-items: center;
		min-height: 2.5rem;
		padding: 0 1rem;
		color: inherit;
		text-decoration: none;
		white-space: nowrap;
	}
	[aria-current] {
		color: var(--on-accent);
		font-weight: 500;
	}
	span {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 0.65rem;
		background: var(--accent);
		transform-origin: 0 0;
	}
	@media (max-width: 30rem) {
		a {
			padding-inline: 0.7rem;
		}
	}
</style>
