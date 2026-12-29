<script lang="ts">
	import { page } from '$app/state';
	import { picture } from '#lib/fox/pictures.ts';
	import type { Season } from '#lib/season.ts';
	// The mascot, standing still. Decorative: the text next to it says what happened. Never used on
	// security warnings.
	type Props = { pose: 'lost' | 'empty' | 'carry' | 'hello'; season?: Season };
	let { pose, season = page.data.season ?? 'none' }: Props = $props();
</script>

{#snippet crate()}
	<path fill="#c98f5c" d="M0-10 20-20 40-10 20 0Z" />
	<path fill="#8a5a34" d="M0-10 20 0V20L0 10Z" />
	<path fill="#6f4527" d="M40-10 20 0V20L40 10Z" />
	<path fill="#a87245" d="M0-10 20 0V4L0-6ZM0 6 20 16V20L0 10Z" />
	<path fill="#875632" d="M40-10 20 0V4L40-6ZM40 6 20 16V20L40 10Z" />
{/snippet}

<svg viewBox="-4 -26 186 128" class={pose} aria-hidden="true">
	<path class="ground" d="M0 96H178V100H0Z" />
	{#if pose === 'lost'}
		<!-- Where a crate should be. -->
		<path
			class="missing"
			d="M134 66 154 56 174 66V86L154 96 134 86ZM134 66 154 76 174 66M154 76V96"
			fill="none"
			stroke-width="1.8"
			stroke-dasharray="4 4"
		/>
	{:else if pose === 'empty'}
		<!-- Open, and nothing in it. -->
		<g transform="translate(134 76)">
			{@render crate()}
			<path fill="#4a2e1a" d="M4-10 20-18 36-10 20-2Z" />
		</g>
	{/if}
	<image
		href={picture(pose, season)}
		data-wears={season}
		x={pose === 'hello' ? 35 : 5}
		y="-26.7"
		width="112.3"
		height="126"
	/>
	{#if pose === 'carry'}
		<!-- Before it, on its hands. -->
		<g transform="translate(56 50) scale(0.95)">
			{@render crate()}
			<path fill="var(--strap)" d="M8.4-5.8 28.4-15.8 31.6-14.2 11.6-4.2V15.8L8.4 14.2Z" />
		</g>
	{/if}
</svg>

<style>
	svg {
		display: block;
		overflow: visible;
		width: 14rem;
		max-width: 100%;
	}
	.carry {
		width: 9rem;
	}
	.ground {
		fill: var(--line);
	}
	.missing {
		stroke: var(--line-strong);
	}
</style>
