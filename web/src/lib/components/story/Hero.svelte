<script lang="ts" module>
	/** The fox ducks and the crate it found rises as the panel is scrolled away. */
	function leave(timeline: gsap.core.Timeline) {
		find(timeline);
		timeline.to('.pile', { y: 60 }, 0);
	}
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import { scrub } from '#lib/story.ts';
	import Dots from './Dots.svelte';
	import Find, { find } from './Find.svelte';
	let { title, children }: { title: string; children: Snippet } = $props();
</script>

<section {@attach scrub(leave, 'top top', 'bottom top')}>
	<Dots />
	<div class="words">
		<h1>{title}</h1>
		{@render children()}
	</div>
	<div class="pile"><Find /></div>
</section>

<style>
	section {
		--dot-lit: var(--glow);
		--focus: 3px solid #1a0d05;
		position: relative;
		isolation: isolate;
		display: grid;
		grid-template-rows: 1fr auto;
		/* Out of the column of the page, up to a sliver from the edges of the window. */
		margin-inline: calc(50% - 50cqw + 0.5rem);
		overflow: hidden;
		border-radius: 1.25rem;
		/* The light behind the pile is where the fox stands out from the orange. */
		background:
			var(--cap),
			radial-gradient(38rem 19rem at 50% 104%, var(--glow) 30%, var(--glow-2) 58%, transparent 100%)
				var(--blaze);
		color: #1a0d05;
	}
	.words {
		display: grid;
		justify-items: center;
		align-content: center;
		gap: 1.5rem;
		padding: clamp(2.5rem, 7vh, 5.5rem) 1.25rem 1.5rem;
		text-align: center;
	}
	h1 {
		max-width: 17ch;
		font-size: clamp(2.375rem, 1.3rem + 4.6vw, 5rem);
		letter-spacing: -0.045em;
		line-height: 1;
	}
	.words > :global(p) {
		max-width: 34rem;
		font-size: 1.125rem;
	}
	.pile {
		width: min(27rem, 82%);
		margin: 0 auto -5.5rem;
	}
	.pile :global(svg) {
		display: block;
		width: 100%;
	}
	@media (max-width: 40rem) {
		.pile {
			margin-bottom: -3rem;
		}
	}
</style>
