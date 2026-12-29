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
	/** What stands around in a season: which thing, in which column of the near hill, how large. */
	const things: Partial<Record<Season, [string, number, number][]>> = {
		snow: [
			['snowman', 2, 1.1],
			['gifts', 9, 1],
			['snowman', 18, 0.9],
			['gifts', 22, 1.1]
		],
		lunar: [
			['lantern-post', 2, 1.1],
			['oranges', 7, 1],
			['firecrackers', 11, 1],
			['lantern-post', 18, 1],
			['oranges', 22, 1]
		],
		spring: [
			['picnic', 2, 1.1],
			['butterfly', 9, 1],
			['butterfly', 13, 0.8],
			['picnic', 18, 0.9],
			['butterfly', 22, 1]
		],
		summer: [
			['umbrella', 2, 1.2],
			['sandcastle', 7, 1.1],
			['ball', 11, 1],
			['starfish', 13, 1],
			['umbrella', 18, 1],
			['sandcastle', 22, 0.9]
		],
		newyear: [
			['firework', 2, 1.1],
			['balloons', 6, 1],
			['party-hat', 9, 1],
			['firework', 12, 0.8],
			['balloons', 17, 0.9],
			['firework', 21, 1]
		],
		ramadan: [
			['fanous', 2, 1.2],
			['dates', 7, 1.1],
			['crescent', 10, 1],
			['teapot', 13, 1],
			['fanous', 18, 1],
			['dates', 22, 1]
		],
		earth: [
			['globe', 2, 1.1],
			['sprout', 7, 1],
			['windmill', 11, 1],
			['sprout', 13, 0.8],
			['globe', 18, 0.9],
			['windmill', 22, 0.9]
		],
		minecraft: [
			['cake', 2, 1.2],
			['pickaxe', 7, 1],
			['blocks', 11, 1],
			['cake', 18, 0.9],
			['blocks', 22, 1.1]
		],
		anniversary: [
			['fox-flag', 2, 1.1],
			['cake', 7, 1],
			['balloons', 11, 1],
			['fox-flag', 18, 1],
			['gifts', 22, 1.1]
		],
		halloween: [
			['jack-o-lantern', 2, 1.2],
			['grave', 7, 1],
			['bat', 9, 1],
			['jack-o-lantern', 11, 0.8],
			['hat', 13, 1],
			['bat', 16, 0.8],
			['jack-o-lantern', 18, 1.1],
			['grave', 22, 0.9]
		],
		autumn: [
			['pumpkin', 2, 1.2],
			['leaves', 7, 1],
			['mushrooms', 11, 1],
			['pumpkin', 13, 0.8],
			['hay', 18, 1],
			['pumpkin', 22, 1]
		]
	};
	/** Each thing as blocks, drawn upwards from the ground: the paint and the shape. */
	const shapes: Record<string, [string, string][]> = {
		snowman: [
			['white', 'M-16-26h32v26h-32ZM-12-46h24v20h-24ZM-9-60h18v14H-9Z'],
			['dark', 'M-12-64h24v4h-24ZM-8-76h16v12H-8ZM-5-56h3v3h-3ZM3-56h3v3H3ZM-2-38h4v4h-4ZM-2-20h4v4h-4Z'],
			['orange', 'M0-52h12v4H0Z'],
			['red', 'M-12-46h24v5h-24ZM6-41h6v14H6Z']
		],
		gifts: [
			['red', 'M-22-20h20v20h-20Z'],
			['green', 'M2-14h18v14H2Z'],
			['gold', 'M-14-20h4v20h-4ZM-18-24h12v4h-12ZM9-14h4v14H9ZM6-18h10v4H6Z']
		],
		'lantern-post': [
			['wood', 'M-2-86h4v86h-4ZM-22-86h44v4h-44Z'],
			[
				'gold',
				'M-20-82h2v8h-2ZM18-82h2v8h-2ZM-25-56h12v4h-12ZM13-56h12v4H13ZM-25-74h12v4h-12ZM13-74h12v4H13Z'
			],
			['red', 'M-29-70h20v14h-20ZM9-70h20v14H9Z']
		],
		oranges: [
			['red', 'M-16-18h32v18h-32Z'],
			['gold', 'M-4-13h8v8h-8Z'],
			['green', 'M-18-48h36v30h-36Z'],
			['orange', 'M-13-43h8v8h-8ZM5-39h8v8H5ZM-7-29h8v8h-8ZM3-48h7v7H3Z']
		],
		firecrackers: [
			['wood', 'M-2-70h4v70h-4Z'],
			['red', 'M-12-62h10v8h-10ZM2-56h10v8H2ZM-12-48h10v8h-10ZM2-42h10v8H2ZM-12-34h10v8h-10ZM2-28h10v8H2Z'],
			['gold', 'M-6-76h12v12H-6Z']
		],
		picnic: [
			['red', 'M-30-6h56v6h-56Z'],
			['white', 'M-22-6h8v6h-8ZM-4-6h8v6h-8ZM14-6h8v6h-8Z'],
			['wood', 'M-16-22h22v16h-22ZM-13-32h3v10h-3ZM0-32h3v10H0ZM-13-35h16v3h-16Z'],
			['white', 'M12-14h8v8h-8Z']
		],
		butterfly: [
			['pink', 'M-12-62h10v10h-10ZM2-62h10v10H2ZM-10-52h8v8h-8ZM2-52h8v8H2Z'],
			['dark', 'M-2-60h4v16h-4Z']
		],
		umbrella: [
			['wood', 'M-2-70h4v70h-4Z'],
			['red', 'M-40-58h80v-8h-10v-8h-14v-8h-32v8h-14v8h-10Z'],
			['white', 'M-24-58h12v-24h-12ZM12-58h12v-24H12Z'],
			['sea', 'M-44-6h34v6h-34Z']
		],
		sandcastle: [
			['sand-dark', 'M-30-24h60v24h-60ZM-30-40h14v16h-14ZM16-40h14v16H16ZM-9-48h18v24H-9Z'],
			['sand-dark', 'M-30-46h5v6h-5ZM-21-46h5v6h-5ZM16-46h5v6h-5ZM25-46h5v6h-5ZM-9-54h5v6h-5ZM4-54h5v6H4Z'],
			['dark', 'M-6-14H6V0H-6Z'],
			['wood', 'M-1-70h2v16h-2Z'],
			['red', 'M1-70h14v8H1Z']
		],
		ball: [
			['white', 'M-14-20h4v-4h20v4h4v16h-4v4h-20v-4h-4Z'],
			['red', 'M-10-24h8v24h-8Z'],
			['gold', 'M6-24h8v4h-4v20H6Z']
		],
		starfish: [['orange', 'M-4-20h8v7h9v7h-6v6H1v-4h-2v4h-6v-6h-6v-7h9Z']],
		pumpkin: [
			['orange', 'M-22-26h44v26h-44ZM-28-20h6v16h-6ZM22-20h6v16h-6Z'],
			['gold', 'M-10-26h4v26h-4ZM6-26h4v26H6Z'],
			['green', 'M-3-36h7v10h-7ZM4-34h10v5H4Z']
		],
		leaves: [
			['orange', 'M-28-8h56v8h-56ZM-18-16h34v8h-34Z'],
			['red', 'M-22-12h10v6h-10ZM6-18h10v6H6Z'],
			['gold', 'M-6-22h12v6H-6ZM16-8h10v6H16Z']
		],
		mushrooms: [
			['white', 'M-14-16h8v16h-8ZM8-10h6v10H8Z'],
			['red', 'M-24-26h28v10h-28ZM-18-32h16v6h-16ZM2-18h18v8H2Z'],
			['white', 'M-19-24h5v5h-5ZM-7-28h5v5h-5ZM8-16h4v4H8Z']
		],
		firework: [
			['gold', 'M-3-132h6v14h-6ZM-3-96h6v14h-6ZM-26-110h14v6h-14ZM12-110h14v6H12Z'],
			['pink', 'M-19-127h7v7h-7ZM12-127h7v7h-7ZM-19-94h7v7h-7ZM12-94h7v7h-7Z'],
			['white', 'M-4-111h8v8h-8Z'],
			['wood', 'M-1-70h2v70h-2Z']
		],
		balloons: [
			['wood', 'M-13-44h2v44h-2ZM11-40h2v40h-2ZM-1-54h2v54h-2Z'],
			['red', 'M-22-66h20v22h-20Z'],
			['gold', 'M-9-80h18v26H-9Z'],
			['pink', 'M4-60h18v20H4Z']
		],
		'party-hat': [
			['pink', 'M-18-10h36v10h-36ZM-12-20h24v10h-24ZM-6-30H6v10H-6Z'],
			['gold', 'M-18-10h36v4h-36ZM-6-30H6v4H-6ZM-4-38h8v8h-8Z']
		],
		fanous: [
			['gold', 'M-3-64h6v8h-6ZM-10-56h20v8h-20ZM-16-48h32v6h-32ZM-16-12h32v6h-32ZM-10-6h20v6h-20Z'],
			['orange', 'M-12-42h24v30h-24Z'],
			['gold', 'M-2-42h4v30h-4ZM-14-42h3v30h-3ZM11-42h3v30h-3Z']
		],
		dates: [
			['white', 'M-24-8h48v8h-48Z'],
			['wood', 'M-18-16h10v8h-10ZM-6-16H4v8H-6ZM8-16h10v8H8ZM-12-24h10v8h-10ZM2-24h10v8H2Z']
		],
		teapot: [
			[
				'gold',
				'M-14-26h28v26h-28ZM-8-34h16v8H-8ZM-3-40h6v6h-6ZM14-20h8v-8h6v6h-6v8h-8ZM-24-22h10v4h-6v10h6v4h-10Z'
			],
			['green', 'M-14-16h28v5h-28Z']
		],
		crescent: [
			['gold', 'M-6-190H18v8H6v8h-8v24h8v8h12v8H-6v-8h-8v-8h-8v-24h8v-8h8Z'],
			['white', 'M24-168h6v6h6v6h-6v6h-6v-6h-6v-6h6Z']
		],
		globe: [
			['wood', 'M-12-6h24v6h-24ZM-3-14h6v8h-6Z'],
			['sea', 'M-14-62h28v6h8v8h6v20h-6v8h-8v6h-28v-6h-8v-8h-6v-20h6v-8h8Z'],
			['green', 'M-14-56h14v8h6v8h-10v-6h-10ZM6-34h14v8H12v6H6ZM-22-32h8v8h-8Z']
		],
		sprout: [
			['wood', 'M-16-10h32v10h-32Z'],
			['green', 'M-2-34h4v24h-4ZM-16-36h14v8h-14ZM2-42h14v8H2Z']
		],
		windmill: [
			['white', 'M-3-70h6v70h-6ZM-4-112h8v36h-8ZM4-74h32v8H4ZM-36-74h32v8h-32ZM-4-64h8v28h-8Z'],
			['gold', 'M-6-76h12v12H-6Z']
		],
		cake: [
			['wood', 'M-26-14h52v14h-52Z'],
			['pink', 'M-26-26h52v12h-52ZM-20-14h8v6h-8ZM8-14h8v6H8Z'],
			['white', 'M-18-38h36v12h-36ZM-12-48h4v10h-4ZM-2-48h4v10h-4ZM8-48h4v10H8Z'],
			['orange', 'M-13-56h6v6h-6ZM-3-56h6v6h-6ZM7-56h6v6H7Z']
		],
		pickaxe: [
			['wood', 'M-3-52h6v52h-6Z'],
			['stone', 'M-24-52h10v-8h28v8h10v10h-8v-8H6v-2H-6v2h-10v8h-8Z']
		],
		blocks: [
			['wood', 'M-32-24h24v24h-24ZM-6-24h24v24H-6ZM-19-48H5v24h-24Z'],
			['green', 'M-32-24h24v8h-24ZM-6-24h24v8H-6ZM-19-48H5v8h-24Z']
		],
		'fox-flag': [
			['wood', 'M-24-80h4v80h-4Z'],
			['orange', 'M-20-78h44v32h-44ZM-14-86h8v8h-8ZM10-86h8v8h-8Z'],
			['white', 'M-10-62h24v16h-24Z'],
			['dark', 'M-8-68h5v6h-5ZM7-68h5v6H7ZM-1-56h6v5h-6Z']
		],
		'jack-o-lantern': [
			['orange', 'M-22-28h44v28h-44ZM-28-22h6v18h-6ZM22-22h6v18h-6Z'],
			['gold', 'M-14-22h8v8h-8ZM6-22h8v8H6ZM-14-10h6v-3h5v3h6v-3h5v3h6v5h-28Z'],
			['green', 'M-4-38h7v10h-7Z']
		],
		grave: [['stone', 'M-18 0v-34h6v-8h24v8h6V0ZM-2-34h4v6h6v4H2v12h-4v-12h-6v-4h6Z']],
		bat: [
			[
				'night',
				'M-4-84h8v14h-8ZM-5-90h3v6h-3ZM2-90h3v6H2ZM-28-86h10v6h6v6h8v8h-10v-4h-8v-4h-6ZM28-86H18v6h-6v6H4v8h10v-4h8v-4h6Z'
			]
		],
		hat: [
			['night', 'M-28-6h56v6h-56ZM-16-22h32v16h-32ZM-10-36h20v14h-20ZM-4-48h18v12H-4Z'],
			['orange', 'M-16-12h32v6h-32Z']
		],
		hay: [
			['gold', 'M-28-28h56v28h-56Z'],
			['wood', 'M-16-28h4v28h-4ZM12-28h4v28h-4Z']
		]
	};
	const ground = (column: number) => 400 - parseInt(heights[column]!, 36) * 48;

	// Drawn upwards from the foot of the trunk.
	const spruce = 'M-28-10h56v-12h-6v-10h-6v-12h-6v-10h-6v-10h-8v10h-6v10h-6v12h-6v10h-6Z';
	const crown = 'M-30-26h60v-24h-8v-14h-14v-8h-20v8h-10v14h-8Z';
</script>

<script lang="ts">
	let { season = 'none' }: { season?: Season } = $props();
</script>

<!-- Hills made of blocks, dressed for the season. -->
<svg class="land" viewBox="0 0 1200 400" preserveAspectRatio="xMidYMax slice">
	{#if season === 'summer'}
		<!-- By the sea: an island and a boat far out. -->
		<g data-object="sea">
			<path class="sand-dark" d="M150 236v-10h24v-8h70v8h30v10Z" />
			<path class="wood" d="M208 218v-40h6v40Z" />
			<path class="green" d="M184 180h24v-10h-10v-6h16v10h6v-10h18v6h-10v10h22v8h-24v-6h-18v6h-24Z" />
			<path class="sea" d="M0 400V236H1200V400Z" />
			<path class="red" d="M880 236h70l-10 14h-50Z" />
			<path class="white" d="M912 232v-52l34 52ZM908 232v-40l-24 40Z" />
		</g>
		<g class="middle">
			<path
				class="foam"
				d="M60 268h48v5H60ZM260 300h64v5h-64ZM470 262h40v5h-40ZM640 292h56v5h-56ZM820 270h44v5h-44ZM1010 304h70v5h-70ZM130 330h52v5h-52ZM540 334h60v5h-60ZM930 338h52v5h-52Z"
			/>
		</g>
	{:else}
		{#if season === 'snow'}<path class="top" d={far} />{/if}
		<path class={['far', { under: season === 'snow' }]} d={far} />
		<g class="middle">
			{#if season === 'snow'}<path class="top" d={middle} />{/if}
			<path class={{ under: season === 'snow' }} d={middle} />
		</g>
	{/if}
	<g class="near">
		{#if season !== 'none'}
			{#each trees as { x, y, size } (x)}
				<g transform="translate({x} {y}) scale({size})">
					<path class="trunk" d="M-5 0v-30H5V0Z" />
					{#if season === 'summer'}
						<!-- A palm; its trunk leans a little. -->
						<path class="wood" d="M-6-30h10v-16h4v-18h8v18H12v16H6v16H-6Z" />
						<path
							class="green"
							d="M-26-58h16v-8h-14v-8h26v8h6v-14h16v8h-8v6h26v8h10v10H42v-8H20v6H4v-6h-12v8h-18Z"
						/>
					{:else if season === 'halloween'}
						<!-- A bare tree. -->
						<path
							class="wood bare"
							d="M-5-30h10v-14h12v-8h12v-14h-6v8h-10v8H5v-20h8v-8H5v4H-5v-12h-6v18h6v14h-10v-10h-10v-12h-6v18h10v10h16Z"
						/>
					{:else if season === 'snow'}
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
		{#each things[season] ?? [] as [name, column, size] (column)}
			<g data-object={name} transform="translate({column * 48 + 24} {ground(column)}) scale({size * 1.35})">
				{#each shapes[name]! as [paint, d], n (n)}<path class={paint} {d} />{/each}
			</g>
		{/each}
		{#if season === 'spring'}
			{#each flowers as { x, y }, n (x)}
				<g transform="translate({x} {y})">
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
	/* Things of a season. Pale by day and dim by night: text lies on top of them. */
	.white,
	.foam {
		fill: light-dark(#fbfdfd, #8290b4);
	}
	.dark {
		fill: light-dark(#6c6668, #171c2b);
	}
	.red {
		fill: light-dark(#df8178, #8f4a4d);
	}
	.orange {
		fill: light-dark(#eea365, #95603c);
	}
	.gold {
		fill: light-dark(#e8c46a, #93793f);
	}
	.green {
		fill: light-dark(#8fbf8a, #33564a);
	}
	.wood {
		fill: light-dark(#bb9579, #54433c);
	}
	.pink {
		fill: light-dark(#eea9c1, #8c5a75);
	}
	.stone {
		fill: light-dark(#b5afc2, #4a455a);
	}
	.night {
		fill: light-dark(#7d6b92, #6f5f88);
	}
	/* Faint enough that writing over them is read as easily as over the hills. */
	[data-object]:not([data-object='sea']),
	.bare {
		opacity: 0.55;
	}
	.sea {
		fill: light-dark(#aedbe4, #16303f);
	}
	.sand-dark {
		fill: light-dark(#dfc48c, #4c4330);
	}
</style>
