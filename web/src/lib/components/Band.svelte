<script lang="ts">
	import type { Picture as Source } from '#lib/server/images.ts';
	import Picture from './Picture.svelte';
	// The colours of a project: its icon, grown until the blocks show. `scene` is a picture of the game.
	let { picture, scene = null }: { picture: Source | null; scene?: Source | null } = $props();
</script>

<div class={{ scene }} aria-hidden="true">
	{#if scene}<Picture src={scene} alt="" width={1600} height={900} />
	{:else if picture}<Picture src={picture} alt="" width={96} height={96} />{/if}
</div>

<style>
	div {
		position: absolute;
		inset: 0 0 auto;
		height: var(--band);
		overflow: hidden;
		background: var(--hill-3);
	}
	div :global(img) {
		width: 100%;
		height: 100%;
		object-fit: cover;
		image-rendering: pixelated;
		opacity: 0.55;
	}
	.scene :global(img) {
		image-rendering: auto;
		opacity: 1;
	}
</style>
