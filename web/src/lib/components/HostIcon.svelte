<script lang="ts">
	import { loader as listed } from '#lib/tags.ts';
	import Icon from './Icon.svelte';
	import Mark from './Mark.svelte';
	// A server wears the mark of its software; without one it is a machine.
	let { loader }: { loader?: string } = $props();
	let svg = $derived(loader ? listed(loader)?.icon : undefined);
</script>

<span class={['host-icon', { machine: !loader }]} aria-hidden="true">
	{#if svg}<Mark {svg} />{:else}<Icon name={loader ? 'server' : 'client'} />{/if}
</span>

<style>
	.host-icon {
		display: grid;
		place-items: center;
		flex: none;
		width: var(--size, 3rem);
		aspect-ratio: 1;
		border-radius: calc(var(--size, 3rem) / 5.5);
		background: var(--marker);
		color: var(--link);
		font-size: calc(var(--size, 3rem) / 2);
	}
	.machine {
		background: var(--ink);
		color: var(--ground);
	}
	.host-icon :global(svg) {
		width: 1em;
		height: 1em;
	}
</style>
