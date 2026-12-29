<script lang="ts" module>
	import type { Season } from '#lib/season.ts';
	/** Steps of `size`, the way hills are made of blocks: `heights` from left to right. */
	const hill = (heights: string, size: number, floor: number) =>
		`M0 400${[...heights].map((h, i) => `V${floor - parseInt(h, 36) * size}H${(i + 1) * size}`).join('')}V400Z`;
	const far = hill('5566788998876554433445667899aa98765544', 32, 330);
	const middle = hill('332211112233445566665544332211122334', 40, 372);
	const heights = '2211001122233322110000112233332211';
	const near = hill(heights, 48, 400);

	/** Trees stand on the near hill, in these columns of it. */
	const trees = [1, 5, 8, 12, 15, 19, 23].map((column) => ({
		x: column * 48 + 24,
		y: 400 - parseInt(heights[column]!, 36) * 48,
		size: 1 + (column % 3) * 0.2
	}));
	const flowers = [3, 6, 10, 14, 17, 21, 24].map((column) => ({
		x: column * 48 + 20,
		y: 400 - parseInt(heights[column]!, 36) * 48
	}));
	// Drawn upwards from the foot of the trunk.
	const spruce = 'M-28-10h56v-12h-6v-10h-6v-12h-6v-10h-6v-10h-8v10h-6v10h-6v12h-6v10h-6Z';
	const crown = 'M-30-26h60v-24h-8v-14h-14v-8h-20v8h-10v14h-8Z';
</script>

<script lang="ts">
	let { season = 'none' }: { season?: Season } = $props();
</script>

<!-- Hills made of blocks, dressed for the season. -->
<svg class="land" viewBox="0 0 1200 400" preserveAspectRatio="xMidYMax slice">
	{#if season === 'snow'}<path class="top" d={far} />{/if}
	<path class={['far', { under: season === 'snow' }]} d={far} />
	<g class="middle">
		{#if season === 'snow'}<path class="top" d={middle} />{/if}
		<path class={{ under: season === 'snow' }} d={middle} />
	</g>
	<g class="near">
		{#if season !== 'none'}
			{#each trees as { x, y, size } (x)}
				<g transform="translate({x} {y}) scale({size})">
					<path class="trunk" d="M-5 0v-30H5V0Z" />
					{#if season === 'snow'}
						<path class="tree" d={spruce} />
						<path class="top" d="M-28-22h56v4h-56ZM-16-44h32v4h-32ZM-4-64h8v4h-8Z" />
						<path class="star" d="M-2-74h4v4h4v4H2v4h-4v-4h-4v-4h4Z" />
						<path class="bauble" d="M-18-17h5v5h-5ZM4-32h5v5H4Z" />
						<path class="star" d="M10-17h5v5h-5ZM-9-37h5v5h-5ZM-1-53h4v4h-4Z" />
					{:else}
						<path class="tree" d={crown} />
						<path class="shade" d="M-30-38h12v12h-12ZM6-50h12v12H6ZM-10-64H2v10h-12ZM18-34h12v8H18Z" />
						{#if season === 'lunar'}
							<!-- Lanterns hang in the branches. -->
							<path
								class="star"
								d="M-21-26h2v4h5v2h-12v-2h5ZM-26-10h12v2h-5v5h-2v-5h-5ZM17-26h2v6h5v2H12v-2h5ZM12-8h12v2h-5v5h-2v-5h-5Z"
							/>
							<path class="bauble" d="M-28-20h16v10h-16ZM10-18h16v10H10Z" />
						{/if}
					{/if}
				</g>
			{/each}
		{/if}
		{#if season !== 'none'}<path class="top" d={near} />{/if}
		<path class={{ under: season !== 'none' }} d={near} />
		{#if season === 'spring' || season === 'summer'}
			{#each flowers as { x, y }, n (x)}
				<g transform="translate({x} {y}) scale({season === 'summer' ? 1.5 : 1})">
					<path class="stem" d="M-1 0v-16h3V0Z" />
					<path
						class={['petal', { other: n % 2 }]}
						d="M-3-22h7v-4h-7ZM-7-18h4v-4h-4ZM4-18h4v-4H4ZM-3-14h7v-4h-7Z"
					/>
					<path class="heart" d="M-3-18h7v-4h-7Z" />
				</g>
			{/each}
		{/if}
	</g>
</svg>

<style>
	svg {
		display: block;
		width: 100%;
		height: 100%;
	}
	.far {
		fill: var(--hill-1);
	}
	.middle {
		fill: var(--hill-2);
	}
	.near {
		fill: var(--hill-3);
	}
	.top {
		fill: var(--top);
	}
	/* What shows above it is its snow, or its grass. */
	.under {
		transform: translateY(9px);
	}
	.trunk,
	.stem {
		fill: var(--trunk);
	}
	.tree {
		fill: var(--tree);
	}
	.shade {
		fill: var(--tree-2);
	}
	.star,
	.heart {
		fill: light-dark(#e3a92b, #e0b64f);
	}
	.bauble {
		fill: light-dark(#cf5a50, #c65f59);
	}
	.petal {
		fill: var(--drift);
	}
	.petal.other {
		fill: var(--drift-2);
	}
</style>
