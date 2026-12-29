<script lang="ts">
	import Strip from '#lib/fox/Strip.svelte';
	// The mascot, running on the spot.
</script>

<div aria-hidden="true">
	<Strip clip="run" seconds={0.6} />
	<svg viewBox="0 0 136 4" preserveAspectRatio="none"><path pathLength="100" d="M0 2H136" /></svg>
</div>

<style>
	div {
		width: var(--runner, 7rem);
	}
	svg {
		display: block;
		width: 100%;
		height: 0.2rem;
		margin-top: -0.15rem;
	}
	path {
		fill: none;
		stroke: var(--line-strong);
		stroke-width: 4;
		stroke-dasharray: 14 6 5 8;
		animation: ground 0.4s linear infinite;
	}
	@keyframes ground {
		to {
			stroke-dashoffset: 33;
		}
	}
</style>
