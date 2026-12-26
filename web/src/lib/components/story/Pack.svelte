<script lang="ts" module>
	/** The mods come down from where they float, the lowest first; then the pack is strapped. */
	export function pack(timeline: gsap.core.Timeline) {
		timeline
			.from('.mod', {
				x: (i) => [-46, 52, -20, 30, -58, 44, 8][i],
				y: (i) => [-26, -34, -44, -20, -34, -40, -40][i],
				duration: 1.4,
				stagger: 0.3
			})
			.from('.straps', { opacity: 0, duration: 0.5 })
			.to({}, { duration: 0.4 });
	}
</script>

<script lang="ts">
	import { at, EDGES, point, type Tone } from '#lib/iso.ts';
	import Box from './Box.svelte';
	import Crate from './Crate.svelte';
	import Figure from './Figure.svelte';
	// The block at the back of the lower layer is never seen, so it is left out.
	const mods: { spot: [number, number, number]; tone?: Tone; sign?: string }[] = [
		{ spot: [1, 0, 0], tone: 'slate', sign: 'M.3.3H.7V.7H.3Z' },
		{ spot: [0, 1, 0], tone: 'ochre', sign: 'M.2.25H.8V.4H.2ZM.2.6H.8V.75H.2Z' },
		{ spot: [1, 1, 0], tone: 'moss', sign: 'M.4.2H.6V.4H.8V.6H.6V.8H.4V.6H.2V.4H.4Z' },
		{ spot: [0, 0, 1], tone: 'plum' },
		{ spot: [1, 0, 1], tone: 'moss', sign: 'M.5.2.8.5.5.8.2.5Z' },
		{ spot: [0, 1, 1], tone: 'slate', sign: 'M.25.25H.45V.45H.25ZM.55.55H.75V.75H.55Z' },
		{ spot: [1, 1, 1] }
	];
</script>

<svg viewBox="-98 -84 190 170" aria-hidden="true">
	<Box x={-0.7} y={-0.7} z={-0.25} w={3.4} d={3.4} h={0.25} tone="steel" />
	{#each mods as { spot, tone, sign }, i (i)}
		<g class="mod">
			{#if tone}
				<g transform={at(...spot)}>
					<Box {tone} />
					{#if sign}
						<path fill="#fff" opacity=".8" transform="matrix(20 10 0 20 -20 -10)" d={sign} />
						<path fill="#fff" opacity=".5" transform="matrix(20 -10 0 20 0 0)" d={sign} />
					{/if}
					<path fill="none" stroke="#1a1a1a" stroke-width=".9" d={EDGES} />
				</g>
			{:else}
				<Crate x={spot[0]} y={spot[1]} z={spot[2]} strap />
			{/if}
		</g>
	{/each}
	<g class="straps" fill="none" stroke="var(--strap)" stroke-width="3">
		<path d="M{point(0, 2, 2)}L{point(2, 2, 2)}L{point(2, 0, 2)}M{point(0, 2)}L{point(2, 2)}L{point(2, 0)}" />
		<path d="M{point(0, 2)}L{point(0, 2, 2)}M{point(2, 2)}L{point(2, 2, 2)}M{point(2, 0)}L{point(2, 0, 2)}" />
	</g>
	<Figure x={0.6} y={4.1} z={-0.25} />
</svg>
