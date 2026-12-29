<script lang="ts">
	import { page } from '$app/state';
	import type { Season } from '#lib/season.ts';
	import { FRAMES, SHAPE, type Clip } from './clips.ts';
	import { picture } from './pictures.ts';
	// The mascot in motion: a strip of pictures that is pulled past a window. Only CSS moves it, so it
	// goes on while scripts are busy. It dresses for the season.
	type Props = { clip: Clip; seconds: number; season?: Season; once?: boolean };
	let { clip, seconds, season = page.data.season ?? 'none', once = false }: Props = $props();
</script>

<span style:aspect-ratio={SHAPE}>
	{#key clip}
		<img
			src={picture(clip, season)}
			alt=""
			draggable="false"
			data-wears={season}
			data-clip={clip}
			class={{ once }}
			style:--frames={FRAMES[clip]}
			style:--seconds="{seconds}s"
		/>
	{/key}
</span>

<style>
	span {
		display: block;
		width: 100%;
		overflow: hidden;
	}
	img {
		display: block;
		width: calc(100% * var(--frames));
		max-width: none;
		height: 100%;
		animation: pull var(--seconds) steps(var(--frames)) infinite;
	}
	/* From the first picture to the last, and there it stays. */
	.once {
		animation: end var(--seconds) steps(var(--frames), jump-none) forwards;
	}
	@keyframes end {
		to {
			transform: translateX(calc(-100% + 100% / var(--frames)));
		}
	}
	@keyframes pull {
		to {
			transform: translateX(-100%);
		}
	}
	/* The first picture of each is a pose. */
	@media (prefers-reduced-motion: reduce) {
		img,
		.once {
			animation: none;
		}
	}
</style>
