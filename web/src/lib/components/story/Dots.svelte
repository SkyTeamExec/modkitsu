<script lang="ts" module>
	import type { gsap as Gsap } from 'gsap';

	const STEP = 14;
	const SIZE = 3;

	/**
	 * Rings of light run over a field of pixels: one when the page opens, then one wherever the
	 * pointer goes. It draws only while a ring is on its way, so an idle page costs nothing.
	 */
	function ripple(gsap: typeof Gsap, canvas: HTMLElement) {
		const field = canvas as HTMLCanvasElement;
		const panel = field.parentElement!;
		const pen = field.getContext('2d')!;
		const rings = new Set<{ x: number; y: number; r: number; power: number }>();
		let width = 0;
		let height = 0;
		const fit = () => {
			({ width, height } = panel.getBoundingClientRect());
			const density = Math.min(devicePixelRatio, 2);
			field.width = width * density;
			field.height = height * density;
			pen.scale(density, density);
			pen.fillStyle = getComputedStyle(field).color;
		};
		const watch = new ResizeObserver(fit);
		watch.observe(panel);

		const draw = () => {
			pen.clearRect(0, 0, width, height);
			for (let y = STEP / 2; y < height; y += STEP)
				for (let x = STEP / 2; x < width; x += STEP) {
					let light = 0;
					for (const ring of rings) {
						const off = Math.abs(Math.hypot(x - ring.x, y - ring.y) - ring.r);
						if (off < 70) light += (1 - off / 70) * ring.power;
					}
					if (light < 0.03) continue;
					const size = SIZE + Math.min(light, 1) * 4;
					pen.globalAlpha = Math.min(light, 0.9);
					pen.fillRect(x - size / 2, y - size / 2, size, size);
				}
			if (!rings.size) gsap.ticker.remove(draw);
		};
		const drop = (x: number, y: number, reach: number, power: number, duration: number) => {
			const ring = { x, y, r: 0, power };
			if (!rings.size) gsap.ticker.add(draw);
			rings.add(ring);
			gsap.to(ring, { r: reach, duration, ease: 'power1.out' });
			gsap.to(ring, { power: 0, duration, ease: 'power2.in', onComplete: () => rings.delete(ring) });
		};

		let last = { x: 0, y: 0 };
		const follow = (e: PointerEvent) => {
			const box = panel.getBoundingClientRect();
			const [x, y] = [e.clientX - box.left, e.clientY - box.top];
			if (rings.size > 5 || Math.hypot(x - last.x, y - last.y) < 110) return;
			last = { x, y };
			drop(x, y, 190, 0.75, 1.1);
		};
		panel.addEventListener('pointermove', follow);
		fit();
		drop(width / 2, height, Math.hypot(width / 2, height), 1, 2.6);

		return () => {
			watch.disconnect();
			panel.removeEventListener('pointermove', follow);
			gsap.ticker.remove(draw);
			pen.clearRect(0, 0, width, height);
		};
	}
</script>

<script lang="ts">
	import { story } from '#lib/story.ts';
</script>

<!-- Fills its parent. The still pixels are a background, so they are there without JavaScript. -->
<canvas aria-hidden="true" {@attach story(ripple)}></canvas>

<style>
	canvas {
		position: absolute;
		z-index: -1;
		inset: 0;
		width: 100%;
		height: 100%;
		color: var(--dot-lit, var(--accent));
		background: conic-gradient(from 270deg at 3px 3px, var(--dot, var(--line)) 25%, transparent 0) 5.5px
			5.5px / 14px 14px;
	}
</style>
