<script lang="ts">
	import { HEIGHT, scene, WIDTH } from '#lib/banner.ts';
	// Only for the eyes: what stands beside it says whose it is.
	let { seed }: { seed: string } = $props();
	const id = $props.id();
	let drawn = $derived(scene(seed));
</script>

<svg
	viewBox="0 0 {WIDTH} {HEIGHT}"
	preserveAspectRatio="xMidYMax slice"
	shape-rendering="crispEdges"
	aria-hidden="true"
>
	<linearGradient {id} x1="0" y1="0" x2="0" y2="1">
		<stop offset="0" stop-color={drawn.sky[0]} />
		<stop offset="1" stop-color={drawn.sky[1]} />
	</linearGradient>
	<rect width={WIDTH} height={HEIGHT} fill="url(#{id})" />
	{#each drawn.blocks as [x, y, width, height, fill, opacity], n (n)}
		<rect {x} {y} {width} {height} {fill} fill-opacity={opacity} />
	{/each}
</svg>

<style>
	svg {
		display: block;
		width: 100%;
		height: 100%;
	}
</style>
