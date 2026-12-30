<script lang="ts" module>
	import { cornersOf, painter } from './gl.ts';
	// One canvas that nobody sees draws all of them, one after the other.
	let room: HTMLCanvasElement;
	let draw: ReturnType<typeof painter> = null;
	let never = false;
	function shared() {
		if (draw && !draw.lost()) return draw;
		// Asking again for every picture would only use up what a page may have.
		if (never) return null;
		room = document.createElement('canvas');
		draw = painter(room);
		never = !draw;
		return draw;
	}
</script>

<script lang="ts">
	import { front } from './picture.ts';
	import { boxes, cape as cloth, type Pixels } from './skin.ts';
	// Small and still, for lists. It turns while a mouse moves over it.
	let { pixels, slim, cape }: { pixels: Pixels; slim: boolean; cape?: Pixels | undefined } = $props();
	const WIDTH = 160;
	const HEIGHT = 240;
	let turned = $state<number>();

	let corners = $derived(
		cornersOf(
			boxes(slim)
				.flatMap(({ faces }) => faces)
				.concat(cape ? cloth : [])
		)
	);
	function snap(canvas: HTMLCanvasElement) {
		const with3d = shared();
		// A browser without WebGL shows them flat.
		if (!with3d) {
			canvas.width = 16;
			canvas.height = 32;
			return front(canvas, pixels, slim);
		}
		canvas.width = WIDTH;
		canvas.height = HEIGHT;
		// A cape is seen from behind.
		with3d(
			{ corners, pixels, cape, yaw: turned ?? (cape ? Math.PI - 0.5 : -0.5), pitch: 0.18 },
			WIDTH,
			HEIGHT
		);
		canvas.getContext('2d')!.drawImage(room, 0, 0);
	}
</script>

<!-- Only for the eyes: the name stands beside it. -->
<canvas
	aria-hidden="true"
	{@attach snap}
	onpointermove={(e) => {
		if (e.pointerType !== 'mouse') return;
		const box = e.currentTarget.getBoundingClientRect();
		turned = ((e.clientX - box.left) / box.width - 0.5) * 4;
	}}
	onpointerleave={() => (turned = undefined)}
></canvas>

<style>
	canvas {
		width: 5.5rem;
		height: 8.25rem;
		object-fit: contain;
		image-rendering: auto;
	}
</style>
