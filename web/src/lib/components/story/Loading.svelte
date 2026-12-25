<script lang="ts" module>
	/** One more crate goes onto the pile. */
	export function load(timeline: gsap.core.Timeline) {
		timeline.to('.mine', { y: 26 }).to('.maker', { x: -8, y: 4 }, 0);
	}
</script>

<script lang="ts">
	import Box from './Box.svelte';
	import Crate from './Crate.svelte';
	import Figure from './Figure.svelte';
</script>

<svg viewBox="-92 -82 184 160" aria-hidden="true">
	<Box x={-1.4} y={-1.4} z={-0.25} w={3.8} d={3.8} h={0.25} tone="steel" />
	<Crate x={-1} y={-1} /><Crate x={0} y={-1} /><Crate x={-1} y={0} /><Crate x={0} y={0} />
	<Crate x={-1} y={-1} z={1} /><Crate x={0} y={-1} z={1} /><Crate x={-1} y={0} z={1} />
	<g class="mine"><Crate x={0} y={0} z={2.3} strap /></g>
	<g class="maker"><Figure x={2.2} y={3.2} z={-0.25} tail /></g>
</svg>
