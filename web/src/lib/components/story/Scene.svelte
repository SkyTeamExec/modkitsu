<script lang="ts">
	import type { Snippet } from 'svelte';
	import { scrub } from '#lib/story.ts';
	type Props = {
		title: string;
		art: Snippet;
		children: Snippet;
		build: (timeline: gsap.core.Timeline) => void;
		flip?: boolean;
	};
	let { title, art, children, build, flip = false }: Props = $props();
</script>

<!-- The picture plays while it is scrolled into view and is finished once it is in the middle. The
     page is never held: whoever wants the next part just scrolls on. -->
<section class={{ flip }} {@attach scrub(build)}>
	<div class="words">
		<h2>{title}</h2>
		{@render children()}
	</div>
	<div class="art">{@render art()}</div>
</section>

<style>
	section {
		display: grid;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--surface);
		overflow: hidden;
	}
	.words {
		display: grid;
		align-content: center;
		gap: 1rem;
		padding: clamp(1.5rem, 4vw, 3.5rem);
	}
	h2 {
		font-size: clamp(1.75rem, 1.2rem + 2vw, 2.75rem);
		letter-spacing: -0.035em;
		line-height: 1.05;
	}
	.words :global(p) {
		max-width: 34rem;
		color: var(--ink-2);
		font-size: 1.0625rem;
	}
	.words :global(p strong) {
		color: var(--ink);
	}
	.art {
		display: grid;
		place-items: center;
		padding: 1.5rem;
		border-top: 1px solid var(--line);
		background: conic-gradient(from 270deg at 3px 3px, var(--line) 25%, transparent 0) 5.5px 5.5px / 14px 14px
			var(--ground);
	}
	.art :global(svg) {
		display: block;
		width: 100%;
		max-width: 32rem;
	}
	@media (min-width: 60rem) {
		section {
			grid-template-columns: 1fr 1fr;
			min-height: 32rem;
		}
		.art {
			border: 0;
			border-inline-start: 1px solid var(--line);
		}
		.flip .art {
			order: -1;
			border: 0;
			border-inline-end: 1px solid var(--line);
		}
	}
</style>
