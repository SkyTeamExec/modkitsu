<script lang="ts" module>
	/** The found crate rises out of the pile while the page scrolls away from it. */
	export function find(timeline: gsap.core.Timeline) {
		timeline.to('.found', { y: -34 }).to('.finder', { y: -6 }, 0).to('.near', { y: 16 }, 0);
	}
</script>

<script lang="ts">
	import Crate from './Crate.svelte';
	import Figure from './Figure.svelte';
	// Crates on each spot of the floor, from the back corner.
	const piles = [
		[4, 3, 3, 1, 2],
		[4, 2, 1, 1, 0],
		[2, 2, 0, 0, 0],
		[3, 1, 0, 0, 0],
		[1, 0, 0, 0, 0]
	];
</script>

<!-- One drawing, used again: the pile would otherwise be most of the page's HTML. -->
{#snippet copy(x: number, y: number, z = 0)}
	<use href="#crate" x={20 * (x - y)} y={10 * (x + y) - 20 * z} />
{/snippet}

<svg viewBox="-112 -92 224 200" aria-hidden="true">
	<defs><g id="crate"><Crate /></g></defs>
	{#each piles as row, x (x)}
		{#each row as height, y (y)}
			{#each { length: height }, z (z)}{@render copy(x, y, z)}{/each}
			{#if x === 1 && y === 1}<g class="found"><Crate {x} {y} z={2} strap /></g>{/if}
			{#if x === 2 && y === 2}<g class="finder"><Figure x={2.5} y={2.5} tail /></g>{/if}
		{/each}
	{/each}
	<g class="near">{@render copy(1.2, 4.4)}{@render copy(4.4, 2)}</g>
</svg>
