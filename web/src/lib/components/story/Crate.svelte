<script lang="ts">
	import { at, EDGES } from '#lib/iso.ts';
	import Box from './Box.svelte';
	// The one with the strap is the mod the story follows.
	type Props = { x?: number; y?: number; z?: number; strap?: boolean };
	let { x = 0, y = 0, z = 0, strap = false }: Props = $props();
</script>

<g transform={at(x, y, z)}>
	<Box />
	<path fill={strap ? 'var(--strap)' : '#a87245'} d="M-20-10 0 0V4L-20-6ZM-20 6 0 16V20L-20 10Z" />
	<path fill={strap ? 'var(--strap-dim)' : '#875632'} d="M20-10 0 0V4L20-6ZM20 6 0 16V20L20 10Z" />
	<path fill="none" stroke="#4a2e1a" stroke-width=".8" d="M-20 0 0 10 20 0M-10-15 10-5" opacity=".55" />
	<path fill="none" stroke="#3b2414" stroke-width=".9" d={EDGES} />
	{#if strap}
		<path fill="var(--strap-lit)" d="M-8.4-15.8 11.6-5.8 8.4-4.2-11.6-14.2Z" />
		<path fill="var(--strap)" d="M11.6-5.8V14.2L8.4 15.8V-4.2Z" />
	{/if}
</g>
