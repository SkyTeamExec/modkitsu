<script lang="ts">
	import type { Picture } from '#lib/server/images.ts';
	let { src, alt, width, height }: { src: Picture; alt: string; width: number; height: number } = $props();
</script>

<picture>
	<source type="image/avif" srcset={src.avif} />
	<img src={src.webp} {alt} {width} {height} loading="lazy" decoding="async" />
</picture>

<style>
	picture {
		display: contents;
	}
	img {
		display: block;
		max-width: 100%;
		height: auto;
	}
</style>
