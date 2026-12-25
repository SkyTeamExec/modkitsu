<script lang="ts" module>
	/** Ten crates in one row become eight and two. */
	export function split(timeline: gsap.core.Timeline) {
		timeline.from('.team', { x: 13, y: 6.5 }).from('.house', { x: -13, y: -6.5 }, 0);
	}
</script>

<script lang="ts">
	import Crate from './Crate.svelte';
	import Figure from './Figure.svelte';
</script>

<svg viewBox="-60 -34 206 128" aria-hidden="true">
	<g class="team">
		{#each { length: 8 }, i (i)}<Crate x={i % 4} y={i < 4 ? 0 : 1} strap />{/each}
	</g>
	<g class="house"><Crate x={5.3} y={0} /><Crate x={5.3} y={1} /></g>
	<Figure x={0.9} y={2.9} tail />
</svg>
