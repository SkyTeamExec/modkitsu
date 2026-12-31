<script lang="ts">
	// One figure over time. The line says how it went; the words say it to
	// everyone, so nothing depends on seeing or hovering the line.
	type Props = {
		title: string;
		points: { at: string; value: number }[];
		/** The top of the scale, if there is a natural one. */ limit?: number;
		say: (value: number) => string;
		/** What it comes to beside the line, such as a total. */ note?: string;
		/** Seconds between two samples. */ step?: number;
	};
	let { title, points, limit, say, note, step = 10 }: Props = $props();
	const W = 300;
	const H = 80;
	let at = $state<number | null>(null);
	let highest = $derived(Math.max(0, ...points.map((p) => p.value)));
	let top = $derived(Math.max(limit ?? 0, highest) || 1);
	let first = $derived(Date.parse(points[0]?.at ?? ''));
	let span = $derived(Date.parse(points.at(-1)?.at ?? '') - first || 1);
	let xy = $derived(
		points.map((p) => [((Date.parse(p.at) - first) / span) * W, H - (p.value / top) * (H - 4) - 1] as const)
	);
	// A silence of some samples is a gap, not a slope.
	let gap = $derived(Math.max(step * 2.5, 60) * 1000);
	let line = $derived(
		xy
			.map(([x, y], i) => {
				const apart = i > 0 && Date.parse(points[i]!.at) - Date.parse(points[i - 1]!.at) > gap;
				return `${i === 0 || apart ? 'M' : 'L'}${x.toFixed(1)} ${y.toFixed(1)}`;
			})
			.join('')
	);
	let area = $derived(
		xy.length
			? `M${xy[0]![0]} ${H}${xy.map(([x, y]) => `L${x.toFixed(1)} ${y.toFixed(1)}`).join('')}V${H}Z`
			: ''
	);
	let shown = $derived(points[at ?? points.length - 1] ?? points.at(-1));
	const clock = (iso: string) =>
		new Date(iso).toLocaleString([], {
			...(span > 20 * 3600_000 && { day: 'numeric', month: 'short' }),
			...{ hour: '2-digit', minute: '2-digit' }
		});

	function point(e: PointerEvent & { currentTarget: SVGElement }) {
		const box = e.currentTarget.getBoundingClientRect();
		const x = ((e.clientX - box.left) / box.width) * W;
		at = xy.reduce((best, [px], i) => (Math.abs(px - x) < Math.abs(xy[best]![0] - x) ? i : best), 0);
	}
</script>

<figure class="panel">
	<figcaption>
		<h3>{title}</h3>
		{#if shown}
			<p>
				<strong>{say(shown.value)}</strong>
				<span class="muted">
					{at === null ? (step > 60 ? 'lately' : 'now') : clock(shown.at)}, highest {say(highest)}
				</span>
			</p>
		{:else}
			<p class="muted">Nothing measured yet.</p>
		{/if}
		{#if note}<p class="muted note">{note}</p>{/if}
	</figcaption>
	{#if points.length > 1}
		<svg
			viewBox="0 0 {W} {H}"
			preserveAspectRatio="none"
			aria-hidden="true"
			onpointermove={point}
			onpointerleave={() => (at = null)}
		>
			<path class="base" d="M0 {H - 0.5}H{W}" />
			{#if at !== null && xy[at]}<path class="base" d="M{xy[at]![0]} 0V{H}" />{/if}
			<path class="area" d={area} />
			<path class="line" d={line} />
		</svg>
		<p class="ends muted" aria-hidden="true">
			<span>{clock(points[0]!.at)}</span><span>{clock(points.at(-1)!.at)}</span>
		</p>
	{/if}
</figure>

<style>
	figure {
		display: grid;
		gap: 0.6rem;
		align-content: start;
		margin: 0;
	}
	h3 {
		font-size: var(--small);
	}
	strong {
		font-size: 1.5rem;
		font-variant-numeric: tabular-nums;
	}
	.note {
		font-size: var(--small);
	}
	svg {
		width: 100%;
		height: 8rem;
		touch-action: pan-y;
	}
	path {
		fill: none;
		vector-effect: non-scaling-stroke;
	}
	.base {
		stroke: var(--line);
	}
	.area {
		fill: color-mix(in oklab, var(--link) 12%, transparent);
	}
	.line {
		stroke: var(--link);
		stroke-width: 2;
		stroke-linejoin: round;
	}
	.ends {
		display: flex;
		justify-content: space-between;
		font-size: var(--small);
	}
</style>
