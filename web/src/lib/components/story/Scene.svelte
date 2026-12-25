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

<section {@attach scrub(build)}>
	<div>
		<div class="words">
			<h2>{title}</h2>
			{@render children()}
		</div>
		{@render art()}
	</div>
</section>

<style>
	div {
		display: grid;
		align-items: center;
		gap: 1.5rem 3rem;
	}
	section {
		padding-block: 2rem;
	}
	.words {
		gap: 0.9rem;
		max-width: 32rem;
	}
	h2 {
		font-size: clamp(1.5rem, 1.1rem + 1.6vw, 2.25rem);
		letter-spacing: -0.01em;
	}
	section :global(svg) {
		display: block;
		width: 100%;
		max-width: 38rem;
		margin-inline: auto;
	}
	@media (min-width: 60rem) {
		section > div {
			grid-template-columns: 5fr 6fr;
		}
	}
	/* The picture holds still while its part is told. The space for that is there from the first
	   paint, and the page itself scrolls as it always does. */
	@media (prefers-reduced-motion: no-preference) and (scripting: enabled) and (min-height: 42rem) {
		section {
			height: 150svh;
			padding: 0;
		}
		section > div {
			position: sticky;
			top: 0;
			height: 100svh;
			align-content: center;
		}
	}
</style>
