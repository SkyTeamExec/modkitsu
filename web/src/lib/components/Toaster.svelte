<script lang="ts">
	import { current } from '#lib/toast.svelte.ts';
</script>

<!-- Always in the page: screen readers announce changes only in a region they know. -->
<div role="status">
	{#if current()}<p>{current()}</p>{/if}
</div>

<style>
	div {
		position: fixed;
		z-index: 2;
		inset-inline-end: 1rem;
		bottom: 1rem;
	}
	p {
		padding: 0.6rem 1rem;
		border-radius: var(--radius);
		background: var(--ink);
		color: var(--ground);
		transition:
			opacity 0.2s,
			transform 0.2s;
		@starting-style {
			opacity: 0;
			transform: translateY(0.5rem);
		}
	}
</style>
