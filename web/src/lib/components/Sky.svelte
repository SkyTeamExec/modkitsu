<script lang="ts" module>
	const stars = [
		...[60, 40, 150, 120, 235, 60, 330, 150, 410, 30, 520, 95, 610, 45, 700, 130, 790, 60, 860, 160],
		...[930, 35, 1010, 110, 1130, 130, 1175, 50]
	];
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { drift } from '#lib/drift.svelte.ts';
	import type { Season } from '#lib/season.ts';
	import Drift from './Drift.svelte';
	import Land from './Land.svelte';
	let { season }: { season: Season } = $props();
	onMount(() => drift.start());
</script>

<!-- Behind every page: the same hills by day and by night. app.css takes the colours of the season
     from here. -->
<div class="sky" data-season={season} aria-hidden="true">
	<svg class="air" viewBox="0 0 1200 400" preserveAspectRatio="xMidYMin slice">
		<g class="night">
			{#each { length: stars.length / 2 }, n (n)}
				<rect x={stars[n * 2]} y={stars[n * 2 + 1]} width={2 + (n % 3)} height={2 + (n % 3)} />
			{/each}
		</g>
		<path
			class="cloud"
			d="M170 96h32V80h64v16h48v16h32v16H138v-16h32ZM720 64h48V48h80v16h32v16h40v16H688V80h32Z"
		/>
	</svg>
	<svg class="sun" viewBox="0 0 64 64">
		<path fill="#ffd9a0" opacity=".45" d="M0 0h64v64H0z" />
		<path fill="#ffc46b" d="M10 10h44v44H10z" />
		<path fill="#ffb347" d="M10 32h22v22H10zM32 10h22v22H32z" opacity=".5" />
	</svg>
	<svg class="moon" viewBox="0 0 64 64">
		<path fill="#2c3754" opacity=".5" d="M0 0h64v64H0z" />
		<!-- Dim enough to read white text on it. -->
		<path fill="#4a567c" d="M10 10h44v44H10z" />
		<path fill="#38436a" d="M18 18h10v10H18zM38 30h8v8h-8zM24 40h8v8h-8z" />
	</svg>
	<div class="land"><Land {season} /></div>
	{#if drift.on && season !== 'none'}<Drift {season} />{/if}
</div>

<style>
	.sky,
	.air,
	.land {
		position: fixed;
		z-index: -1;
		inset: 0;
	}
	.sky {
		overflow: hidden;
		pointer-events: none;
	}
	.air,
	.land {
		width: 100%;
		height: 60vh;
	}
	.land {
		top: auto;
		height: 62vh;
	}
	.night {
		fill: #55628c;
		opacity: 0;
	}
	.cloud {
		fill: var(--cloud);
	}
	.sun,
	.moon {
		position: absolute;
		top: calc(4rem + 3vh);
		right: 5vw;
		width: clamp(3rem, 6vw, 5rem);
	}
	.moon {
		display: none;
	}
	[data-season='summer'] .sun {
		width: clamp(4rem, 9vw, 7.5rem);
	}
	/* Clear of the buttons that close a page's heading. */
	@media (min-width: 60rem) {
		.sun,
		.moon {
			right: 21vw;
		}
	}
	:global(:root[data-theme='dark']) .sun {
		display: none;
	}
	:global(:root[data-theme='dark']) .moon {
		display: block;
	}
	:global(:root[data-theme='dark']) .night {
		opacity: 1;
	}
	@media (prefers-color-scheme: dark) {
		:global(:root[data-theme='']) .sun {
			display: none;
		}
		:global(:root[data-theme='']) .moon {
			display: block;
		}
		:global(:root[data-theme='']) .night {
			opacity: 1;
		}
	}
	/* Walking down a page, the near hills pass sooner than the far ones. */
	@supports (animation-timeline: scroll()) {
		.land :global(.middle),
		.land :global(.near),
		.sun,
		.moon {
			animation: pass linear both;
			animation-timeline: scroll(root);
		}
		.land :global(.middle) {
			--by: 24px;
		}
		.land :global(.near) {
			--by: 64px;
		}
		.sun,
		.moon {
			--by: -12vh;
		}
	}
	@keyframes pass {
		to {
			translate: 0 var(--by);
		}
	}
	@media (forced-colors: active) {
		.sky {
			display: none;
		}
	}
</style>
