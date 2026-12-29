<script lang="ts">
	import Runner from './Runner.svelte';
	// In the place of what is still on its way.
	let { text = 'Loading' }: { text?: string } = $props();
</script>

<div class="panel" role="status">
	<Runner />
	<p class="muted">{text}</p>
</div>

<style>
	div {
		display: grid;
		justify-items: center;
		gap: 0.75rem;
		padding-block: 2.5rem;
		/* Whatever is there at once does not flash. */
		animation: come 0.25s 0.2s backwards;
	}
	@keyframes come {
		from {
			opacity: 0;
		}
	}
</style>
