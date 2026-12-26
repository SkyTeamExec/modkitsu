<script lang="ts" module>
	/** The fox pushes the lid up from inside, then the players hop on. */
	export function open(timeline: gsap.core.Timeline) {
		timeline
			.from('.fox', { y: 28, duration: 1.2 }, 0.7)
			.from('.rabbit', { x: -30, y: -26, opacity: 0, duration: 1 }, 1.5)
			.from('.badger', { x: 30, y: -26, opacity: 0, duration: 1 }, 1.9)
			.to({}, { duration: 0.4 });
	}
</script>

<script lang="ts">
	import { point } from '#lib/iso.ts';
	import Box from './Box.svelte';
	import Figure from './Figure.svelte';
	const vents = [0.5, 0.9, 1.3, 1.7, 2.1];
</script>

<svg viewBox="-112 -80 224 200" aria-hidden="true">
	<!-- The server: two units of a rack, seen from above. -->
	<Box x={-0.4} y={-0.4} z={-1.3} w={4.8} d={4.8} h={0.6} tone="dark" />
	<Box x={-0.4} y={-0.4} z={-0.6} w={4.8} d={4.8} h={0.6} tone="steel" />
	<path
		stroke="#2f3337"
		stroke-width="2.5"
		d={vents
			.map(
				(x) =>
					`M${point(x, 4.4, -0.2)}L${point(x, 4.4, -0.42)}M${point(x, 4.4, -0.9)}L${point(x, 4.4, -1.12)}`
			)
			.join('')}
	/>
	{#each [3.3, 3.7] as x (x)}
		<path stroke="#9be0ae" stroke-width="3" d="M{point(x, 4.4, -0.24)}V{10 * (x + 4.4) + 8}" />
		<path stroke="var(--strap-lit)" stroke-width="3" d="M{point(x, 4.4, -0.94)}V{10 * (x + 4.4) + 22}" />
	{/each}
	<path
		fill="#4a2e1a"
		d="M{point(0.5, 0.5, 1.1)}L{point(2.3, 0.5, 1.1)}L{point(2.3, 2.3, 1.1)}L{point(0.5, 2.3, 1.1)}Z"
	/>
	<!-- Its feet stay inside the crate while it crouches. -->
	<clipPath id="inside">
		<path
			d="M-112-80H112V{point(2.3, 0.5).split(' ')[1]}L{point(2.3, 0.5)}L{point(2.3, 2.3)}L{point(
				0.5,
				2.3
			)}H-112Z"
		/>
	</clipPath>
	<g clip-path="url(#inside)">
		<g class="fox">
			<Figure x={1.5} y={1.5} z={-0.1} />
			<Box x={0.4} y={0.4} z={2.5} w={2} d={2} h={0.18} />
			<path
				fill="var(--strap)"
				d="M{point(0.4, 1.25, 2.68)}L{point(2.4, 1.25, 2.68)}L{point(2.4, 1.25, 2.5)}L{point(
					2.4,
					1.55,
					2.5
				)}L{point(2.4, 1.55, 2.68)}L{point(0.4, 1.55, 2.68)}Z"
			/>
		</g>
	</g>
	<!-- The near sides of the crate, in front of whoever is inside. -->
	<path
		fill="#8a5a34"
		d="M{point(0.5, 2.3, 1.1)}L{point(2.3, 2.3, 1.1)}L{point(2.3, 2.3)}L{point(0.5, 2.3)}Z"
	/>
	<path
		fill="#6f4527"
		d="M{point(2.3, 0.5, 1.1)}L{point(2.3, 2.3, 1.1)}L{point(2.3, 2.3)}L{point(2.3, 0.5)}Z"
	/>
	<path
		fill="#a87245"
		d="M{point(0.5, 2.3, 1.1)}L{point(2.3, 2.3, 1.1)}L{point(2.3, 2.3, 0.9)}L{point(0.5, 2.3, 0.9)}Z"
	/>
	<path
		fill="#875632"
		d="M{point(2.3, 0.5, 1.1)}L{point(2.3, 2.3, 1.1)}L{point(2.3, 2.3, 0.9)}L{point(2.3, 0.5, 0.9)}Z"
	/>
	<path
		fill="var(--strap)"
		d="M{point(2.3, 1.25, 1.1)}L{point(2.3, 1.55, 1.1)}L{point(2.3, 1.55)}L{point(2.3, 1.25)}Z"
	/>
	<g class="rabbit"><Figure kind="rabbit" x={1.5} y={3.6} /></g>
	<g class="badger"><Figure kind="badger" x={3.6} y={1.5} /></g>
</svg>
