<script lang="ts" generics="T">
	import { tick, type Snippet } from 'svelte';
	import { play } from '#lib/motion.ts';
	import Icon from './Icon.svelte';
	// The first `keep` of a list that may be long. "More" opens the rest in a box that scrolls.
	// What is chosen always shows. Without JavaScript the box is open.
	type Props = { items: T[]; keep: number; label: string; key: (item: T) => string; each: Snippet<[T]> };
	let { items, keep, label, key, each }: Props = $props();
	const id = $props.id();
	let box: HTMLElement;
	let open = $state(false);
	// A button that brings a single one is no use.
	let long = $derived(items.length > keep + 1);

	async function toggle() {
		const from = box.offsetHeight;
		open = !open;
		await tick();
		if (!open) box.scrollTop = 0;
		await play(box, { height: [`${from}px`, `${box.offsetHeight}px`] }, 'soft');
		// Null if somebody left the page meanwhile.
		box?.style.removeProperty('height');
	}
</script>

<div class={['few', { long, open }]} {id} bind:this={box}>
	{#each items as item, n (key(item))}
		<span class={{ rest: long && n >= keep }}>{@render each(item)}</span>
	{/each}
</div>
{#if long}
	<button type="button" class="needs-js quiet" aria-expanded={open} aria-controls={id} onclick={toggle}>
		{open ? 'Less' : 'More'}<span class="visually-hidden"> of {label}</span><Icon name="down" />
	</button>
{/if}

<style>
	.few {
		display: flex;
		flex-wrap: wrap;
		align-content: start;
		gap: 0.4rem;
	}
	.few > span {
		display: contents;
	}
	.long.open {
		max-height: 13rem;
		padding: 0.6rem;
		overflow-y: auto;
		overscroll-behavior: contain;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--ground);
		scrollbar-width: thin;
	}
	@media not (scripting: none) {
		.few:not(.open) > .rest:not(:has(:checked, :focus)) {
			display: none;
		}
	}
	@media (scripting: none) {
		.long {
			max-height: 13rem;
			padding: 0.25rem;
			overflow-y: auto;
		}
	}
	button {
		justify-self: start;
		min-height: 2.25rem;
		margin-top: 0.35rem;
		background: none;
	}
	button:hover {
		background: var(--hover);
	}
	button > :global(svg) {
		transition: transform 0.35s var(--spring);
	}
	[aria-expanded='true'] > :global(svg) {
		transform: rotate(180deg);
	}
</style>
