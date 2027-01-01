<script lang="ts">
	import { untrack } from 'svelte';
	import { prefersReducedMotion } from 'svelte/motion';
	import { cubicOut } from 'svelte/easing';
	import Flag from '#lib/components/Flag.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { arc, blocks, middle, seen, shownLinks, type Point } from './globe.ts';
	import world from './world.json';
	// Places on a planet of blocks. It turns by itself until somebody takes hold of it, looks closer at a
	// place or stops it. It is loaded only by who looks at it: the map is 40 KB.
	type Place = { country: string; label: string; good: boolean };
	type Props = {
		places: Place[];
		/** Pairs of countries that are connected. */
		links: { from: string; to: string }[];
		chosen: string | null;
	};
	let { places, links, chosen = $bindable() }: Props = $props();
	const points = world.points as unknown as Record<string, Point>;
	const land = blocks(world.land);
	/** Smaller blocks for a closer look; made when first asked for. */
	let finer: typeof land | undefined;

	let view = $state.raw(untrack(() => middle(places.map((p) => points[p.country]!).filter(Boolean))));
	let zoom = $state(1);
	let turning = $state(!prefersReducedMotion.current);
	let held = $state(false);
	/** The way to a place that was chosen. */
	let way: { from: typeof view; by: { lon: number; lat: number }; since: number } | null = null;
	const TRIP = 700; // ms
	const SPEED = 5; // degrees a second

	const look = (lon: number, lat: number) => (view = { lon, lat: Math.max(-80, Math.min(80, lat)) });
	$effect(() => {
		const to = chosen && points[chosen];
		if (!to) return void (way = null);
		untrack(() => {
			if (prefersReducedMotion.current) return look(to[0], to[1]);
			// The short way around.
			const lon = ((((to[0] - view.lon) % 360) + 540) % 360) - 180;
			way = { from: view, by: { lon, lat: to[1] - view.lat }, since: performance.now() };
		});
	});
	$effect(() => {
		let last = performance.now();
		let owed = 0;
		// Out of sight it stands still: nothing is drawn that nobody sees.
		let shown = true;
		const watch = new IntersectionObserver(([entry]) => (shown = entry!.isIntersecting));
		watch.observe(ball);
		let frame = requestAnimationFrame(function step(now) {
			frame = requestAnimationFrame(step);
			// After a while in another tab it goes on, it does not jump.
			const passed = Math.min(now - last, 100);
			last = now;
			if (!shown) return;
			if (way) {
				const t = cubicOut(Math.min(1, Math.max(0, now - way.since) / TRIP));
				look(way.from.lon + way.by.lon * t, way.from.lat + way.by.lat * t);
				if (t === 1) way = null;
			} else if (turning && !held && !chosen) {
				// It turns slowly: thirty pictures a second are enough.
				owed += passed;
				if (owed < 33) return;
				look(view.lon - (SPEED * owed) / 1000, view.lat);
				owed = 0;
			}
		});
		return () => {
			cancelAnimationFrame(frame);
			watch.disconnect();
		};
	});

	const SHADES = 7;
	/** How far above the sea the tops of the blocks are. */
	const LIFT = 1.022;
	const COLOURS = {
		grass: [122, 200, 92],
		sand: [233, 209, 140],
		snow: [240, 248, 255]
	} as const;
	const paint = (kind: keyof typeof COLOURS, light: number) =>
		`rgb(${COLOURS[kind].map((c, i) => Math.round(c * light + [6, 14, 40][i]! * (1 - light))).join(' ')})`;
	let side = $state(0);
	/** Draws the sea and the blocks. The places and what connects them lie over it. */
	function planet(canvas: HTMLCanvasElement) {
		const ctx = canvas.getContext('2d')!;
		const sized = new ResizeObserver(([entry]) => (side = Math.round(entry!.contentRect.width)));
		sized.observe(canvas);
		$effect(() => {
			const dense = Math.min(devicePixelRatio || 1, 2);
			if (canvas.width !== side * dense) canvas.width = canvas.height = side * dense;
			if (!side) return;
			const r = side * dense * 0.4 * zoom;
			const mid = (side * dense) / 2;
			ctx.clearRect(0, 0, canvas.width, canvas.height);
			const air = ctx.createRadialGradient(mid, mid, r * 0.97, mid, mid, r * 1.16);
			air.addColorStop(0, 'rgb(110 185 255 / 0.55)');
			air.addColorStop(1, 'rgb(110 185 255 / 0)');
			ctx.fillStyle = air;
			ctx.fillRect(0, 0, canvas.width, canvas.height);
			const sea = ctx.createRadialGradient(mid - r * 0.4, mid - r * 0.45, r * 0.05, mid, mid, r);
			sea.addColorStop(0, '#4aa3e0');
			sea.addColorStop(0.55, '#2467b3');
			sea.addColorStop(1, '#12285c');
			ctx.fillStyle = sea;
			ctx.beginPath();
			ctx.arc(mid, mid, r, 0, 7);
			ctx.fill();

			// Blocks of one colour are drawn as one shape. The light comes from the upper left.
			// This runs for thousands of blocks in every frame of a turning globe, so nothing is made
			// anew for each: the turning of lib `turned` is written out here.
			const tops: Record<string, Path2D> = {};
			const [lon, lat] = [(view.lon * Math.PI) / 180, (view.lat * Math.PI) / 180];
			const [cl, sl, cp, sp] = [Math.cos(lon), Math.sin(lon), Math.cos(lat), Math.sin(lat)];
			const corners = new Float64Array(8);
			for (const block of zoom < 2 ? land : (finer ??= blocks(world.land, 1))) {
				const [bx, by, bz] = block.at;
				const front = bx * cl + by * sl;
				const z = cp * front + sp * bz;
				if (z < 0.02) continue;
				const x = by * cl - bx * sl;
				const y = sp * front - cp * bz;
				const lit = Math.max(0, -0.45 * x - 0.5 * y + 0.74 * z);
				const key = `${block.kind} ${Math.round(lit * SHADES)}`;
				const top = (tops[key] ??= new Path2D());
				for (let i = 0; i < 4; i++) {
					const c = block.corners[i]!;
					corners[i * 2] = c[1] * cl - c[0] * sl;
					corners[i * 2 + 1] = sp * (c[0] * cl + c[1] * sl) - cp * c[2];
				}
				const out = r * LIFT;
				top.moveTo(mid + corners[0]! * out, mid + corners[1]! * out);
				for (let i = 2; i < 8; i += 2) top.lineTo(mid + corners[i]! * out, mid + corners[i + 1]! * out);
				top.closePath();
			}
			// What the blocks stand on is their tops again, a little nearer to the middle.
			const under = new Path2D();
			for (const path of Object.values(tops)) under.addPath(path);
			ctx.save();
			ctx.translate(mid, mid);
			ctx.scale(1 / LIFT, 1 / LIFT);
			ctx.translate(-mid, -mid);
			ctx.fillStyle = 'rgb(7 20 50 / 0.55)';
			ctx.fill(under);
			ctx.restore();
			for (const [key, path] of Object.entries(tops)) {
				const [kind, shade] = key.split(' ') as [keyof typeof COLOURS, string];
				ctx.fillStyle = paint(kind, 0.55 + (0.45 * Number(shade)) / SHADES);
				ctx.fill(path);
			}
		});
		return () => sized.disconnect();
	}

	let ball: HTMLDivElement;
	let last: { x: number; y: number } | null = null;
	function drag(e: PointerEvent) {
		if (!last) return;
		way = null;
		const degrees = 180 / Math.PI / ((ball.clientWidth / 2.5) * zoom);
		look(view.lon - (e.clientX - last.x) * degrees, view.lat + (e.clientY - last.y) * degrees);
		last = { x: e.clientX, y: e.clientY };
	}
	const drop = () => ((last = null), (held = false));

	let marks = $derived(
		places
			.filter((p) => points[p.country])
			.map((p) => {
				const [x, y, z] = seen(points[p.country]!, view, LIFT);
				// The picture is 250 wide, and the globe 200.
				const share = (n: number) => 50 + n * 40 * zoom;
				return { ...p, left: share(x), top: share(y), front: z > 0.08 };
			})
			.filter((m) => m.front && Math.abs(m.left - 50) < 49 && Math.abs(m.top - 50) < 49)
	);
</script>

<div class="globe">
	<!-- Only the picture is turned by hand; whoever uses the keyboard goes through the places. -->
	<div
		class="ball"
		role="presentation"
		bind:this={ball}
		onpointerdown={(e) => {
			if (e.target instanceof Element && e.target.closest('button')) return;
			ball.setPointerCapture(e.pointerId);
			last = { x: e.clientX, y: e.clientY };
			held = true;
		}}
		onpointermove={drag}
		onpointerup={drop}
		onpointercancel={drop}
	>
		<canvas {@attach planet} aria-hidden="true"></canvas>
		<svg viewBox="{-125 / zoom} {-125 / zoom} {250 / zoom} {250 / zoom}" aria-hidden="true">
			{#each shownLinks(links, chosen) as l (`${l.from} ${l.to}`)}
				{const d = $derived(points[l.from] && points[l.to] ? arc(points[l.from]!, points[l.to]!, view) : '')}
				<path class={{ link: true, strong: chosen === l.from || chosen === l.to }} {d} />
				<path class="carried" {d} />
			{/each}
		</svg>
		{#each marks as m (m.country)}
			<!-- Something to press stands still while a pointer or the keyboard is on it. -->
			<button
				type="button"
				class={{ mark: true, good: m.good }}
				style:left="{m.left}%"
				style:top="{m.top}%"
				aria-pressed={chosen === m.country}
				aria-label={m.label}
				onpointerenter={() => (held = true)}
				onpointerleave={() => (held = false)}
				onfocus={() => (held = true)}
				onblur={() => (held = false)}
				onclick={() => (chosen = chosen === m.country ? null : m.country)}
			>
				<span><Flag code={m.country} />{m.label}</span>
			</button>
		{/each}
	</div>
	{#if links.length > shownLinks(links, null).length && !chosen}
		<p class="muted hint">Press a place to see what it is connected to.</p>
	{/if}
	<div class="tools">
		<button
			type="button"
			aria-label={turning ? 'Stop turning' : 'Turn by itself'}
			data-tip={turning ? 'Stop turning' : 'Turn by itself'}
			onclick={() => (turning = !turning)}
		>
			<Icon name={turning ? 'stop' : 'play'} />
		</button>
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
	.hint {
		margin: 0.5rem 3.5rem 0;
		text-align: center;
		font-size: var(--small);
	}
	.ball {
		position: relative;
		overflow: hidden;
		aspect-ratio: 1;
		max-width: min(44rem, 72svh);
		margin-inline: auto;
		cursor: grab;
		/* Up and down still scrolls the page on a phone. */
		touch-action: pan-y;
		user-select: none;
	}
	.ball:active {
		cursor: grabbing;
	}
	canvas,
	svg {
		position: absolute;
		inset: 0;
		display: block;
		width: 100%;
		height: 100%;
	}
	path {
		fill: none;
		stroke-linecap: round;
		vector-effect: non-scaling-stroke;
	}
	.link {
		stroke: rgb(255 255 255 / 0.55);
		stroke-width: 1.5;
	}
	.strong {
		stroke: #fff;
		stroke-width: 3;
	}
	.carried {
		stroke: #ffb36b;
		stroke-width: 6;
		stroke-dasharray: 0.1 60;
		animation: carry 1.6s linear infinite;
	}
	@keyframes carry {
		to {
			stroke-dashoffset: -60.1;
		}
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
		/* Not `transform`: pressing a button animates that, and the mark would move off its place. */
		translate: -50% -50%;
	}
	.mark::before {
		content: '';
		width: 0.95rem;
		height: 0.95rem;
		border: 2px solid #fff;
		border-radius: 0.2rem;
		background: var(--bad);
		box-shadow: 0 0 0 0.25rem rgb(7 20 50 / 0.35);
	}
	/* Not told apart by colour alone: one that is away is a square on its corner. */
	.mark:not(.good)::before {
		rotate: 45deg;
	}
	.good::before {
		background: var(--accent);
	}
	.mark[aria-pressed='true']::before {
		width: 1.3rem;
		height: 1.3rem;
	}
	.mark span {
		position: absolute;
		bottom: 100%;
		display: flex;
		align-items: center;
		gap: 0.45rem;
		padding: 0.3rem 0.7rem;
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
	.tools {
		position: absolute;
		right: 0;
		bottom: 0;
		display: grid;
		gap: 0.35rem;
	}
	.tools button {
		width: 2.75rem;
		padding: 0;
	}
</style>
