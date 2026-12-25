<script lang="ts" module>
	/** The three come together at the crates while the page scrolls on. */
	export function gather(timeline: gsap.core.Timeline) {
		timeline.to('.top', { y: -22 }).to('.left', { x: 10, y: 5 }, 0).to('.right', { x: -10, y: 5 }, 0);
	}
</script>

<script lang="ts">
	import Crate from './Crate.svelte';
	import Figure from './Figure.svelte';
</script>

<svg viewBox="-92 -62 184 140" aria-hidden="true">
	<Crate x={-1} y={0} /><Crate x={0} y={-1} /><Crate /><Crate x={-1} y={0} z={1} />
	<g class="top"><Crate z={1} strap /></g>
	<g class="left"><Figure kind="rabbit" x={-0.2} y={2.9} /></g>
	<g class="right"><Figure kind="badger" x={2.9} y={-0.2} /></g>
	<Figure x={2.1} y={2.1} tail />
</svg>
