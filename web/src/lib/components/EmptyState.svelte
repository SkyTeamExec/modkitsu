<script lang="ts">
	import type { Snippet } from 'svelte';
	import Fox from './Fox.svelte';
	let { title, children }: { title: string; children: Snippet } = $props();
</script>

<div>
	<Fox pose="empty" />
	<h2>{title}</h2>
	{@render children()}
</div>

<style>
	div {
		display: grid;
		justify-items: start;
		gap: 0.75rem;
		padding: 2rem 1.5rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--surface);
	}
	h2 {
		margin-top: 0.5rem;
	}
</style>
