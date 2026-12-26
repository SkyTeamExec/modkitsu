<!-- The mark: a cube seen corner-on that is a fox's head. Drawn in dev/brand.ts, for paper and for
     other sites; here it takes the colours of the season. -->
<svg viewBox="0 0 64 64" aria-hidden="true">
	<path class="plain" d="M8 28V3L26 19ZM8 28 32 40V63L8 51Z" />
	<path class="dim" d="M56 28V3L38 19ZM56 28 32 40V63L56 51Z" />
	<path class="lit" d="M32 16 56 28 32 40 8 28Z" />
	<path class="cheek" d="M8 40 32 52V63L8 51Z" />
	<path class="cheek far" d="M56 40 32 52V63L56 51Z" />
	<path class="dark" d="M14 35 20 38V44L14 41ZM50 35 44 38V44L50 41ZM26 49 32 46 38 49 32 55Z" />
</svg>

<style>
	svg {
		width: 1.9rem;
		height: 1.9rem;
		flex: none;
	}
	.lit {
		fill: var(--strap-lit);
	}
	.plain {
		fill: var(--strap);
	}
	.dim {
		fill: var(--strap-dim);
	}
	.cheek {
		fill: #ffe3cd;
	}
	.cheek.far {
		fill: #efc3a2;
	}
	.dark {
		fill: #1f2330;
	}
	@media (forced-colors: active) {
		path {
			fill: CanvasText;
		}
		.lit,
		.cheek,
		.dark {
			fill: Canvas;
		}
	}
</style>
