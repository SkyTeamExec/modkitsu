<script lang="ts">
	import Runner from './Runner.svelte';
	// While another page or an answer is on its way: a bar at once, and the mascot if it takes longer.
</script>

<div class="line" aria-hidden="true"></div>
<div class="pill" role="status"><Runner />Loading</div>

<style>
	.line {
		position: fixed;
		z-index: 6;
		inset: 0 0 auto;
		height: 3px;
		background: var(--accent);
		transform-origin: left;
		/* Most pages are there before it is seen. */
		animation: line 8s 0.15s cubic-bezier(0.1, 0.7, 0.2, 1) both;
	}
	.pill {
		--runner: 3rem;
		position: fixed;
		z-index: 6;
		inset: 5rem 1rem auto;
		display: flex;
		align-items: center;
		gap: 0.75rem;
		width: fit-content;
		margin-inline: auto;
		padding: 0.5rem 1.25rem 0.5rem 1rem;
		border: 1px solid var(--line);
		border-radius: 99rem;
		background: var(--panel);
		box-shadow: var(--shadow);
		font-weight: 500;
		pointer-events: none;
		animation: pill 0.3s 0.45s var(--spring) backwards;
	}
	@keyframes line {
		from {
			transform: scaleX(0);
		}
		to {
			transform: scaleX(0.92);
		}
	}
	@keyframes pill {
		from {
			opacity: 0;
			transform: translateY(-0.75rem) scale(0.9);
		}
	}
</style>
