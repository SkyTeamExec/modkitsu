<script lang="ts">
	import { TYPES, type ProjectType } from '#lib/content.ts';
	import { glide } from '#lib/motion.ts';
	import Icon from './Icon.svelte';
	// Chooses a type of project; `href` is the page that shows it ('' for all of them). `only` offers just these.
	type Props = { type: string; href: (type: string) => string; only?: string[] };
	let { type, href, only }: Props = $props();
	const slide = glide();
	let all = $derived(
		[['', 'Everything'], ...Object.entries(TYPES).map(([id, { many }]) => [id, many])].filter(
			([id]) => !only || only.includes(id!)
		)
	);
</script>

<nav aria-label="Type">
	{#each all as [id, label] (id)}
		<a href={href(id!)} aria-current={type === id ? 'true' : undefined} data-sveltekit-reset="false">
			{#if type === id}<span {@attach slide}></span>{/if}
			{#if id}<Icon name={id as ProjectType} />{/if}{label}
		</a>
	{/each}
</nav>

<style>
	nav {
		display: flex;
		gap: 0.25rem;
		margin-inline: calc(-1 * var(--gutter));
		padding: 0.25rem var(--gutter);
		overflow-x: auto;
		scrollbar-width: none;
	}
	a {
		position: relative;
		isolation: isolate;
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		flex: none;
		min-height: 2.75rem;
		padding: 0 1.1rem;
		border-radius: 0.8rem;
		color: var(--ink);
		text-decoration: none;
	}
	a:hover {
		background: var(--hover);
	}
	a[aria-current] {
		color: var(--on-chosen);
	}
	span {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 0.8rem;
		background: var(--chosen);
		transform-origin: 0 0;
	}
</style>
