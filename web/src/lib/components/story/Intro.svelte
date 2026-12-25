<script lang="ts">
	import type { Snippet } from 'svelte';
	import { scrub } from '#lib/story.ts';
	type Props = {
		title: string;
		art: Snippet;
		children: Snippet;
		build: (timeline: gsap.core.Timeline) => void;
	};
	let { title, art, children, build }: Props = $props();
</script>

<!-- The first picture of a page: finished as it stands, it moves only as it is scrolled away. -->
<section {@attach scrub(build, 'top top', 'bottom top')}>
	<div>
		<h1>{title}</h1>
		{@render children()}
	</div>
	{@render art()}
</section>

<style>
	section {
		display: grid;
		align-items: center;
		gap: 1.25rem 3rem;
	}
	div {
		display: grid;
		justify-items: start;
		gap: 1rem;
	}
	h1 {
		font-size: clamp(1.75rem, 1.2rem + 2.4vw, 2.75rem);
	}
	section :global(svg) {
		width: 100%;
		max-width: 38rem;
		margin-inline: auto;
	}
	@media (min-width: 60rem) {
		section {
			grid-template-columns: 5fr 6fr;
			min-height: min(52rem, 100svh - 7rem);
		}
	}
</style>
