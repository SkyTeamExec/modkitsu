<script lang="ts">
	// An icon that an administrator gave to an entry of a list.
	let { svg }: { svg: string } = $props();
</script>

<!-- eslint-disable-next-line svelte/no-at-html-tags -- catalog rebuilds it from plain shapes (services/catalog/icon.go) -->
{#if svg}<span aria-hidden="true">{@html svg}</span>{/if}

<style>
	span {
		display: inline-flex;
		flex: none;
	}
	span :global(svg) {
		width: 1.15em;
		height: 1.15em;
	}
</style>
