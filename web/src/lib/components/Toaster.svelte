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
		z-index: 4;
		inset-inline: 1rem;
		top: 5rem;
		width: fit-content;
		margin-inline: auto;
		pointer-events: none;
	}
	p {
		padding: 0.6rem 1rem;
		border-radius: 99rem;
		background: var(--cap), var(--ink);
		color: var(--ground);
		transition:
			opacity 0.2s,
			transform 0.45s var(--spring);
		@starting-style {
			opacity: 0;
			transform: translateY(-2.5rem);
		}
	}
</style>
