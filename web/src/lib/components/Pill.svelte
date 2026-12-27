<script lang="ts">
	import type { Snippet } from 'svelte';
	// A short fact in a rounded box. `tip` says more to a pointer; put it into words elsewhere too.
	let { children, tip }: { children: Snippet; tip?: string } = $props();
</script>

<span data-tip={tip}>{@render children()}</span>

<style>
	/* The line is as high as the letters need, so that they stand in the middle with an icon beside them. */
	span {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		height: 1.75rem;
		padding: 0 0.7rem;
		border: 1px solid var(--line);
		border-radius: 99rem;
		background: var(--ground);
		color: var(--ink-2);
		font-size: var(--small);
		line-height: 1;
		white-space: nowrap;
	}
</style>
