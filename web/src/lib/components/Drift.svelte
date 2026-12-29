<script lang="ts">
	import type { Season } from '#lib/season.ts';
	// Snowflakes, lanterns, petals, fireflies, leaves, bats,
	// confetti, stars, seedlings, blocks or sparks. Only transforms and opacity move, so that the page does
	// not have to be painted again. Whoever wants less motion gets none (app.css), and sees none.
	let { season }: { season: Season } = $props();
	// Spread by the golden ratio: even, and without a pattern.
	const spread = (n: number, by: number) => (n * by) % 1;
	const bits = Array.from({ length: 36 }, (_, n) => {
		const [x, size, pace] = [spread(n, 0.618), spread(n, 0.382), spread(n, 0.271)];
		return { x: x * 100, size: 5 + Math.round(size * 6), time: 13 + pace * 13, sway: 3 + size * 7 };
	});
</script>

<div class={season}>
	{#each bits as { x, size, time, sway }, n (n)}
		<i
			style:left="{x}%"
			style:width="{size}px"
			style:--time="{time}s"
			style:--late="{-spread(n, 0.457) * time}s"
			style:--sway="{n % 2 ? sway : -sway}vw"
		></i>
	{/each}
</div>

<style>
	div {
		position: absolute;
		inset: 0;
	}
	i {
		position: absolute;
		top: -2rem;
		aspect-ratio: 1;
		background: var(--drift);
		animation: fall var(--time) var(--late) linear infinite;
	}
	.spring i {
		border-radius: 0 60%;
	}
	.autumn i {
		width: 11px;
		border-radius: 0 70% 0 40%;
	}
	.autumn i:nth-child(3n) {
		background: var(--drift-2);
	}
	/* They do not fall: they rise a little, and glow. */
	.summer i {
		top: auto;
		bottom: 4vh;
		width: 5px;
		box-shadow: 0 0 10px 3px var(--drift);
		opacity: 0;
		animation-name: glow;
	}
	/* These rise, too: red paper with gold above and below. */
	.lunar i {
		top: auto;
		bottom: -2rem;
		width: 13px;
		aspect-ratio: 4 / 5;
		border-radius: 35%;
		background: linear-gradient(var(--drift-2) 18%, var(--drift) 0 82%, var(--drift-2) 0);
		box-shadow: 0 0 12px 2px var(--drift-2);
		animation-name: rise;
	}
	/* They are larger than snow. */
	.lunar i:nth-child(n + 19) {
		width: 8px;
		opacity: 0.6;
	}
	/* Bats cross from side to side, flapping by their outline. */
	.halloween i {
		top: auto;
		bottom: 30vh;
		width: 22px;
		aspect-ratio: 2;
		clip-path: polygon(
			0 0,
			30% 25%,
			42% 0,
			50% 30%,
			58% 0,
			70% 25%,
			100% 0,
			85% 100%,
			68% 70%,
			50% 100%,
			32% 70%,
			15% 100%
		);
		animation-name: rise;
	}
	.halloween i:nth-child(n + 13) {
		display: none;
	}
	.newyear i {
		width: 7px;
		aspect-ratio: 1 / 2;
	}
	.newyear i:nth-child(3n) {
		background: var(--drift-2);
	}
	.newyear i:nth-child(3n + 1) {
		background: var(--edge-2);
	}
	/* Four points, drifting down slowly. */
	.ramadan i {
		width: 12px;
		clip-path: polygon(50% 0, 62% 38%, 100% 50%, 62% 62%, 50% 100%, 38% 62%, 0 50%, 38% 38%);
		animation-duration: calc(var(--time) * 2.5);
	}
	.ramadan i:nth-child(n + 19) {
		display: none;
	}
	.earth i {
		border-radius: 0 70%;
	}
	.earth i:nth-child(3n),
	.minecraft i:nth-child(3n),
	.anniversary i:nth-child(3n) {
		background: var(--drift-2);
	}
	.minecraft i {
		width: 9px;
	}
	.anniversary i {
		width: 8px;
		rotate: 45deg;
	}
	/* Half as many on a phone. */
	@media (max-width: 48rem) {
		i:nth-child(even) {
			display: none;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		div {
			display: none;
		}
	}
	@keyframes fall {
		50% {
			transform: translate(var(--sway), 52vh) rotate(180deg);
		}
		to {
			transform: translate(0, 106vh) rotate(360deg);
		}
	}
	@keyframes rise {
		50% {
			transform: translate(var(--sway), -54vh) rotate(5deg);
		}
		to {
			transform: translate(0, -110vh) rotate(-5deg);
		}
	}
	@keyframes glow {
		20%,
		60% {
			opacity: 0.9;
		}
		40% {
			opacity: 0.25;
		}
		80%,
		to {
			opacity: 0;
		}
		to {
			transform: translate(var(--sway), -60vh);
		}
	}
</style>
