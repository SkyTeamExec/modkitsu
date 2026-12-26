<script lang="ts" module>
	/** The crate rides through the gate; the light passes over it; then it gets its tag. */
	export function scan(timeline: gsap.core.Timeline) {
		timeline
			.from('.checked', { x: -76, y: -38, duration: 3 })
			.from('.queue', { x: -30, y: -15, duration: 3 }, 0)
			.fromTo('.beam', { opacity: 0.25 }, { opacity: 0.9, duration: 0.75, yoyo: true, repeat: 1 }, 0.8)
			.from('.tag', { opacity: 0, y: 8, duration: 0.8 }, 2.8)
			.to({}, { duration: 0.4 });
	}
</script>

<script lang="ts">
	import { point } from '#lib/iso.ts';
	import Box from './Box.svelte';
	import Crate from './Crate.svelte';
	const rollers = Array.from({ length: 13 }, (_, i) => -3.2 + i * 0.7);
	const legs = [-2.6, 1.2, 5];
</script>

<svg viewBox="-112 -82 224 200" aria-hidden="true">
	{#each legs as x (x)}<Box {x} y={1.15} z={-1.2} w={0.2} d={0.2} h={1} tone="dark" />{/each}
	<Box x={1.4} y={-0.45} w={0.4} d={0.3} z={-1.2} h={3.2} tone="dark" />
	<Box x={-3.6} y={-0.15} z={-0.3} w={9} d={1.5} h={0.3} tone="steel" />
	<path
		fill="none"
		stroke="#6d747a"
		d={rollers.map((x) => `M${point(x, -0.05)}L${point(x, 1.25)}`).join('')}
	/>
	<g class="queue"><Crate x={-3.1} y={0.1} /><Crate x={-1.2} y={0.1} /></g>
	<path
		class="beam"
		fill="var(--strap-lit)"
		opacity=".45"
		d="M{point(1.6, -0.15)}L{point(1.6, 1.35)}L{point(1.6, 1.35, 1.6)}L{point(1.6, -0.15, 1.6)}Z"
	/>
	<g class="checked"><Crate x={3.8} y={0.1} strap /></g>
	<Box x={1.4} y={1.35} w={0.4} d={0.3} z={-1.2} h={3.2} tone="dark" />
	<Box x={1.3} y={-0.55} w={0.6} d={2.3} z={1.7} h={0.45} tone="dark" />
	<path
		fill="var(--strap)"
		d="M{point(1.9, 0.1, 1.98)}L{point(1.9, 1.1, 1.98)}L{point(1.9, 1.1, 1.86)}L{point(1.9, 0.1, 1.86)}Z"
	/>
	<g class="tag">
		<path fill="none" class="string" d="M74 27V-33" />
		<rect x="12" y="-68" width="98" height="35" rx="2" />
		<path fill="none" class="tick" stroke-width="2.4" d="M19-50.5 23-46.5 30-54.5" />
		<text x="36" y="-53.6">No known</text>
		<text x="36" y="-41.6">threats found</text>
	</g>
</svg>

<style>
	rect {
		fill: var(--surface);
		stroke: var(--ok);
	}
	.string {
		stroke: var(--line-strong);
	}
	.tick {
		stroke: var(--ok);
	}
	text {
		fill: var(--ok);
		font-size: 9.6px;
		font-weight: 600;
	}
</style>
