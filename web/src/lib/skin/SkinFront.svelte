<script lang="ts">
	import { front } from './picture.ts';
	import type { Pixels } from './skin.ts';
	// Flat and small, for lists: a page can only have a few pictures in 3D.
	let { pixels, slim }: { pixels: Pixels; slim: boolean } = $props();
</script>

<canvas width="16" height="32" {@attach (canvas) => front(canvas, pixels, slim)}></canvas>

<style>
	canvas {
		width: 4rem;
		height: 8rem;
		image-rendering: pixelated;
	}
</style>
