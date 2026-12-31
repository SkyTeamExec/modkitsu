<script lang="ts">
	import { untrack } from 'svelte';
	import { Tween, prefersReducedMotion } from 'svelte/motion';
	import { cubicOut } from 'svelte/easing';
	import Icon from '#lib/components/Icon.svelte';
	import { arc, grid, land, middle, seen, type Point } from './globe.ts';
	import world from './world.json';
	// Places on a globe that can be turned. It is loaded only by who looks at it: the map is 40 KB.
	type Place = { country: string; label: string; good: boolean };
	type Props = {
		places: Place[];
		/** Pairs of countries, and whether to point them out. */
		links: { from: string; to: string }[];
		chosen: string | null;
	};
	let { places, links, chosen = $bindable() }: Props = $props();
	const points = world.points as unknown as Record<string, Point>;

	const start = untrack(() => middle(places.map((p) => points[p.country]!).filter(Boolean)));
	const view = new Tween(start, { duration: 600, easing: cubicOut });
	let zoom = $state(1);

	$effect(() => {
		const to = chosen && points[chosen];
		if (to) untrack(() => turn(to[0], to[1], !prefersReducedMotion.current));
	});
	function turn(lon: number, lat: number, slowly = false) {
		// The short way around.
		const from = view.current.lon;
		const by = ((((lon - from) % 360) + 540) % 360) - 180;
		void view.set({ lon: from + by, lat: Math.max(-80, Math.min(80, lat)) }, { duration: slowly ? 600 : 0 });
	}

	let globe: HTMLDivElement;
	let last: { x: number; y: number } | null = null;
	function drag(e: PointerEvent) {
		if (!last) return;
		const degrees = 180 / Math.PI / ((globe.clientWidth / 2.5) * zoom);
		const { lon, lat } = view.current;
		turn(lon - (e.clientX - last.x) * degrees, lat + (e.clientY - last.y) * degrees);
		last = { x: e.clientX, y: e.clientY };
	}

	let marks = $derived(
		places
			.filter((p) => points[p.country])
			.map((p) => {
				const [x, y, z] = seen(points[p.country]!, view.current);
				// The picture is 250 wide, and the globe 200.
				const share = (n: number) => 50 + n * 40 * zoom;
				return { ...p, left: share(x), top: share(y), front: z > 0 };
			})
			.filter((m) => m.front && Math.abs(m.left - 50) < 49 && Math.abs(m.top - 50) < 49)
	);
</script>

<div class="globe">
	<!-- Only the picture is turned by hand; whoever uses the keyboard goes through the places. -->
	<div
		class="ball"
		role="presentation"
		bind:this={globe}
		onpointerdown={(e) => {
			if (e.target instanceof Element && e.target.closest('button')) return;
			globe.setPointerCapture(e.pointerId);
			last = { x: e.clientX, y: e.clientY };
		}}
		onpointermove={drag}
		onpointerup={() => (last = null)}
		onpointercancel={() => (last = null)}
	>
		<svg viewBox="{-125 / zoom} {-125 / zoom} {250 / zoom} {250 / zoom}" aria-hidden="true">
			<circle class="sea" r="100" />
			<path class="grid" d={grid(view.current)} />
			<path class="land" d={land(world.land, view.current)} />
			<circle class="edge" r="100" />
			{#each links as l (`${l.from} ${l.to}`)}
				<path
					class={{ link: true, strong: chosen === l.from || chosen === l.to }}
					d={points[l.from] && points[l.to] ? arc(points[l.from]!, points[l.to]!, view.current) : ''}
				/>
			{/each}
		</svg>
		{#each marks as m (m.country)}
			<button
				type="button"
				class={{ mark: true, good: m.good }}
				style:left="{m.left}%"
				style:top="{m.top}%"
				aria-pressed={chosen === m.country}
				aria-label={m.label}
				onclick={() => (chosen = chosen === m.country ? null : m.country)}
			>
				<span>{m.label}</span>
			</button>
		{/each}
	</div>
	<div class="zoom">
		<button type="button" aria-label="Closer" disabled={zoom >= 6} onclick={() => (zoom *= 1.5)}>
			<Icon name="plus" />
		</button>
		<button
			type="button"
			aria-label="Farther"
			disabled={zoom <= 1}
			onclick={() => (zoom = Math.max(1, zoom / 1.5))}
		>
			<Icon name="minus" />
		</button>
	</div>
</div>

<style>
	.globe {
		position: relative;
	}
	.ball {
		position: relative;
		overflow: hidden;
		aspect-ratio: 1;
		max-width: min(40rem, 68svh);
		margin-inline: auto;
		cursor: grab;
		/* Up and down still scrolls the page on a phone. */
		touch-action: pan-y;
		user-select: none;
	}
	.ball:active {
		cursor: grabbing;
	}
	svg {
		display: block;
		width: 100%;
		height: 100%;
	}
	path,
	circle {
		vector-effect: non-scaling-stroke;
	}
	.sea {
		fill: color-mix(in oklab, var(--link) 9%, var(--ground));
	}
	.land {
		fill: color-mix(in oklab, var(--ink) 22%, var(--ground));
		stroke: var(--ground);
		stroke-width: 0.75;
		stroke-linejoin: round;
	}
	.grid,
	.edge {
		fill: none;
		stroke: var(--line);
	}
	.link {
		fill: none;
		stroke: var(--link);
		stroke-width: 1.5;
		stroke-linecap: round;
		opacity: 0.6;
	}
	.strong {
		stroke-width: 3;
		opacity: 1;
	}
	.mark {
		position: absolute;
		display: grid;
		place-items: center;
		width: 2.25rem;
		min-height: 2.25rem;
		height: 2.25rem;
		padding: 0;
		border: 0;
		border-radius: 50%;
		background: none;
		box-shadow: none;
		transform: translate(-50%, -50%);
	}
	.mark::before {
		content: '';
		width: 0.9rem;
		height: 0.9rem;
		border: 2px solid var(--surface);
		border-radius: 50%;
		background: var(--bad);
	}
	/* Not told apart by colour alone: one that is away is a square. */
	.mark:not(.good)::before {
		border-radius: 0.2rem;
	}
	.good::before {
		background: var(--ok);
	}
	.mark[aria-pressed='true']::before {
		width: 1.25rem;
		height: 1.25rem;
	}
	.mark span {
		position: absolute;
		bottom: 100%;
		padding: 0.2rem 0.6rem;
		border: 1px solid var(--line);
		border-radius: 99rem;
		background: var(--surface);
		color: var(--ink);
		font-size: var(--small);
		font-weight: 500;
		white-space: nowrap;
		pointer-events: none;
		visibility: hidden;
	}
	.mark:is(:hover, :focus-visible, [aria-pressed='true']) {
		z-index: 1;
	}
	.mark:is(:hover, :focus-visible, [aria-pressed='true']) span {
		visibility: visible;
	}
	.zoom {
		position: absolute;
		right: 0;
		bottom: 0;
		display: grid;
		gap: 0.35rem;
	}
	.zoom button {
		width: 2.75rem;
		padding: 0;
	}
</style>
