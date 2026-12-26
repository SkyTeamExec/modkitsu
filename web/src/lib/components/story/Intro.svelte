<script lang="ts">
	import type { Snippet } from 'svelte';
	import { scrub } from '#lib/story.ts';
	import Dots from './Dots.svelte';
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
	<div class="art"><Dots />{@render art()}</div>
</section>

<style>
	section {
		display: grid;
		align-items: stretch;
		gap: 2rem 3rem;
		padding-top: 1rem;
	}
	div {
		display: grid;
		justify-items: start;
		align-content: center;
		gap: 1.25rem;
		font-size: 1.125rem;
	}
	h1 {
		font-size: clamp(2.25rem, 1.4rem + 3.4vw, 4rem);
		letter-spacing: -0.04em;
		line-height: 1.02;
	}
	.art {
		position: relative;
		isolation: isolate;
		padding: 2rem 1.25rem;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--surface);
	}
	.art :global(svg) {
		width: 100%;
		max-width: 34rem;
		margin-inline: auto;
	}
	@media (min-width: 60rem) {
		section {
			grid-template-columns: 1fr 1fr;
			min-height: min(38rem, 100svh - 8rem);
		}
	}
</style>
