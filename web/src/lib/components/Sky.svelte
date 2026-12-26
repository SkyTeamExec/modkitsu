<script lang="ts" module>
	/** Steps of `size`, the way hills are made of blocks: `heights` from left to right. */
	const hill = (heights: string, size: number, floor: number) =>
		`M0 400${[...heights].map((h, i) => `V${floor - parseInt(h, 36) * size}H${(i + 1) * size}`).join('')}V400Z`;
	const far = hill('5566788998876554433445667899aa98765544', 32, 330);
	const middle = hill('332211112233445566665544332211122334', 40, 372);
	const near = hill('2211001122233322110000112233332211', 48, 400);
	const stars = [
		...[60, 40, 150, 120, 235, 60, 330, 150, 410, 30, 520, 95, 610, 45, 700, 130, 790, 60, 860, 160],
		...[930, 35, 1010, 110, 1130, 130, 1175, 50]
	];
</script>

<!-- Behind every page: the same hills by day and by night. -->
<div aria-hidden="true">
	<svg class="air" viewBox="0 0 1200 400" preserveAspectRatio="xMidYMin slice">
		<g class="night">
			{#each { length: stars.length / 2 }, n (n)}
				<rect x={stars[n * 2]} y={stars[n * 2 + 1]} width={2 + (n % 3)} height={2 + (n % 3)} />
			{/each}
		</g>
		<path
			class="cloud"
			d="M170 96h32V80h64v16h48v16h32v16H138v-16h32ZM720 64h48V48h80v16h32v16h40v16H688V80h32Z"
		/>
	</svg>
	<svg class="sun" viewBox="0 0 64 64">
		<path fill="#ffd9a0" opacity=".45" d="M0 0h64v64H0z" />
		<path fill="#ffc46b" d="M10 10h44v44H10z" />
		<path fill="#ffb347" d="M10 32h22v22H10zM32 10h22v22H32z" opacity=".5" />
	</svg>
	<svg class="moon" viewBox="0 0 64 64">
		<path fill="#2c3754" opacity=".5" d="M0 0h64v64H0z" />
		<!-- Dim enough to read white text on it. -->
		<path fill="#4a567c" d="M10 10h44v44H10z" />
		<path fill="#38436a" d="M18 18h10v10H18zM38 30h8v8h-8zM24 40h8v8h-8z" />
	</svg>
	<svg class="land" viewBox="0 0 1200 400" preserveAspectRatio="xMidYMax slice">
		<path class="far" d={far} />
		<path class="middle" d={middle} />
		<path class="near" d={near} />
	</svg>
</div>

<style>
	div,
	.air,
	.land {
		position: fixed;
		z-index: -1;
		inset: 0;
	}
	div {
		overflow: hidden;
		pointer-events: none;
	}
	.air,
	.land {
		width: 100%;
		height: 60vh;
	}
	.land {
		top: auto;
		height: 62vh;
	}
	.night {
		fill: #55628c;
		opacity: 0;
	}
	.cloud {
		fill: var(--cloud);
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
	.sun,
	.moon {
		position: absolute;
		top: calc(4rem + 3vh);
		right: 5vw;
		width: clamp(3rem, 6vw, 5rem);
	}
	.moon {
		display: none;
	}
	/* Clear of the buttons that close a page's heading. */
	@media (min-width: 60rem) {
		.sun,
		.moon {
			right: 21vw;
		}
	}
	:global(:root[data-theme='dark']) .sun {
		display: none;
	}
	:global(:root[data-theme='dark']) .moon {
		display: block;
	}
	:global(:root[data-theme='dark']) .night {
		opacity: 1;
	}
	@media (prefers-color-scheme: dark) {
		:global(:root[data-theme='']) .sun {
			display: none;
		}
		:global(:root[data-theme='']) .moon {
			display: block;
		}
		:global(:root[data-theme='']) .night {
			opacity: 1;
		}
	}
	/* Walking down a page, the near hills pass sooner than the far ones. */
	@supports (animation-timeline: scroll()) {
		.middle,
		.near,
		.sun,
		.moon {
			animation: pass linear both;
			animation-timeline: scroll(root);
		}
		.middle {
			--by: 24px;
		}
		.near {
			--by: 64px;
		}
		.sun,
		.moon {
			--by: -12vh;
		}
	}
	@keyframes pass {
		to {
			translate: 0 var(--by);
		}
	}
	@media (forced-colors: active) {
		div {
			display: none;
		}
	}
</style>
