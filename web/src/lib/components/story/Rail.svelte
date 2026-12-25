<script lang="ts">
	import { scrub } from '#lib/story.ts';
	import Crate from './Crate.svelte';
	// Steps in their order, with a crate that rides down beside them as they are read.
	let { steps }: { steps: [title: string, text: string][] } = $props();
</script>

<div
	class="rail"
	{@attach scrub((timeline) => timeline.to('.rider', { yPercent: 100 }), 'top center', 'bottom center')}
>
	<ol>
		{#each steps as [title, text] (title)}
			<li>
				<h3>{title}</h3>
				<p>{text}</p>
			</li>
		{/each}
	</ol>
	<div class="track">
		<div class="rider"><svg viewBox="-21 -21 42 42" aria-hidden="true"><Crate strap /></svg></div>
	</div>
</div>

<style>
	.rail {
		display: grid;
		grid-template-columns: 3.5rem minmax(0, 1fr);
		gap: 1.25rem;
		max-width: 44rem;
	}
	.track {
		grid-area: 1 / 1;
		background: linear-gradient(var(--line-strong), var(--line-strong)) center / 4px 100% no-repeat;
	}
	/* As tall as the way down, so that moving by its own height ends at the bottom. */
	.rider {
		height: calc(100% - 3.5rem);
	}
	svg {
		display: block;
		width: 3.5rem;
	}
	ol {
		display: grid;
		grid-area: 1 / 2;
		gap: 2.25rem;
		padding: 0.9rem 0;
		list-style: none;
	}
	h3 {
		margin-bottom: 0.25rem;
		font-size: 1.1875rem;
		font-weight: 600;
	}
</style>
