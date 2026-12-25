<script lang="ts">
	import type { Snippet } from 'svelte';
	let { tone = 'warn', children }: { tone?: 'warn' | 'bad'; children: Snippet } = $props();
</script>

<div class={tone}>{@render children()}</div>

<style>
	div {
		padding: 0.75rem 1rem;
		border: 1px solid var(--line);
		border-inline-start: 4px solid var(--warn);
		border-radius: var(--radius);
		background: var(--surface);
	}
	.bad {
		border-inline-start-color: var(--bad);
	}
</style>
