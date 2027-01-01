<!-- The floating island, drawn by the graphics card. Decoration only: without WebGL2 the panel keeps its colour. -->
<script lang="ts">
	import { Renderer, heroWorld } from '../../voxel.js';

	import type { Season } from '#lib/season.ts';

	let { season = 'none', seed = 7 }: { season?: Season; seed?: number } = $props();
	// Only a change of value draws again: new page data with the same season would otherwise run the
	// attachment again on the same canvas, whose context was just given up.
	let dress = $derived(season);
	let island = $derived(seed);

	// The same answer as theme() in lib/theme.ts, which the launcher cannot take along with its imports.
	const dark = () =>
		(document.documentElement.dataset.theme ||
			(matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')) === 'dark'
			? 1
			: 0;

	const draw = (island: number, dress: Season) => (canvas: HTMLCanvasElement) => {
		const renderer = new Renderer(canvas);
		if (!renderer.gl) return;
		const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
		let night = dark();
		let started = 0;
		let frame = 0;
		let seen = false;
		let ready = false;

		const paint = (now: number) => {
			frame = 0;
			started ||= now;
			const target = dark();
			night += Math.max(-0.02, Math.min(0.02, target - night));
			const time = still ? 0 : now / 1000;
			const width = canvas.clientWidth;
			const aspect = width / (canvas.clientHeight || 1);
			const narrow = width < 640;
			renderer.draw({
				time,
				night: still ? target : night,
				build: still ? 1 : Math.min(1, (now - started) / 2100),
				cam: {
					angle: 0.66 + Math.sin(time * 0.12) * 0.07,
					pitch: 0.42,
					dist: narrow ? 152 : aspect < 1.3 ? 112 : 94,
					at: [0, 1 + Math.sin(time * 0.7) * 0.16, 0],
					shift: narrow ? [0.05, -0.34] : [0.44, -0.07]
				}
			});
			if (!still && seen) frame = requestAnimationFrame(paint);
		};
		const wake = () => {
			if (ready && !frame) frame = requestAnimationFrame(paint);
		};

		// The page is painted first: building the island takes a few hundred milliseconds on a slow phone.
		const build = setTimeout(() => {
			renderer.load(heroWorld(island, dress));
			ready = true;
			wake();
		});
		// Nothing is drawn while it is out of sight.
		const sight = new IntersectionObserver(([entry]) => {
			seen = entry!.isIntersecting;
			if (seen) wake();
		});
		sight.observe(canvas);
		const size = new ResizeObserver(wake);
		size.observe(canvas);
		const theme = new MutationObserver(wake);
		theme.observe(document.documentElement, { attributeFilter: ['data-theme'] });
		const device = matchMedia('(prefers-color-scheme: dark)');
		device.addEventListener('change', wake);

		return () => {
			clearTimeout(build);
			cancelAnimationFrame(frame);
			sight.disconnect();
			size.disconnect();
			theme.disconnect();
			device.removeEventListener('change', wake);
			// A browser keeps only a few of these alive.
			renderer.gl?.getExtension('WEBGL_lose_context')?.loseContext();
		};
	};
</script>

<!-- A new canvas for a new island: a context that was given up cannot be had again from the same one. -->
{#key `${island} ${dress}`}
	<canvas aria-hidden="true" {@attach draw(island, dress)}></canvas>
{/key}

<style>
	canvas {
		position: absolute;
		z-index: -2;
		inset: 0;
		display: block;
		width: 100%;
		height: 100%;
	}
</style>
