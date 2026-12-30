<script lang="ts">
	import { untrack } from 'svelte';
	import { cornersOf, HALF, painter } from './gl.ts';
	import { posed, type Motion } from './poses.ts';
	import { boxes, cape as cloth, pick, rotation, type Pixels, type Texel } from './skin.ts';
	// A player in 3D. It draws only when something changed, so that it costs nothing to look at.
	type Props = {
		pixels: Pixels;
		slim: boolean;
		cape?: Pixels | undefined;
		label: string;
		/** Parts that are not shown. */
		hidden?: ReadonlySet<string>;
		outer?: boolean;
		/** It moves, over and over. Not while painting: a pixel is found on the player as built. */
		motion?: Motion;
		/** Shows where pixels begin and lets them be painted. */
		layer?: 0 | 1;
		onpaint?: (where: Texel, first: boolean) => void;
		ondone?: () => void;
	};
	const nothing: ReadonlySet<string> = new Set();
	let {
		pixels,
		slim,
		cape,
		label,
		hidden = nothing,
		outer = true,
		motion = 'stand',
		layer = 0,
		onpaint,
		ondone
	}: Props = $props();

	let canvas: HTMLCanvasElement;
	let yaw = $state(-0.5);
	let pitch = $state(0.18);
	let size = $state({ width: 0, height: 0 });
	let failed = $state(false);
	let draw = $state.raw<ReturnType<typeof painter>>(null);

	function prepare() {
		// An effect calls this, which may not read what it writes: it would run again and drop the context.
		const made = painter(canvas);
		draw = made;
		// Lost for the moment is not the same as never able.
		failed = !made && !canvas.getContext('webgl')?.isContextLost();
	}
	$effect(() => {
		prepare();
		// Graphics drivers restart now and then.
		const lost = (e: Event) => (e.preventDefault(), (draw = null));
		canvas.addEventListener('webglcontextlost', lost);
		canvas.addEventListener('webglcontextrestored', prepare);
		const watch = new ResizeObserver(([entry]) => {
			const { width, height } = entry!.contentRect;
			size = { width, height };
		});
		watch.observe(canvas);
		const old = canvas;
		return () => {
			watch.disconnect();
			old.removeEventListener('webglcontextlost', lost);
			old.removeEventListener('webglcontextrestored', prepare);
			untrack(() => draw)?.drop();
		};
	});

	/** Seconds into the motion; a hidden page asks for no frames, so then it rests. */
	let time = $state(0);
	$effect(() => {
		if (motion === 'stand') return;
		const from = performance.now();
		let frame = requestAnimationFrame(function step(now) {
			time = Math.max(0, now - from) / 1000;
			frame = requestAnimationFrame(step);
		});
		return () => cancelAnimationFrame(frame);
	});

	let corners = $derived(
		cornersOf(
			posed(
				boxes(slim).filter((b) => !hidden.has(b.part) && (outer || !b.layer)),
				motion,
				motion === 'stand' ? 0 : time
			).concat(cape ? cloth : [])
		)
	);
	$effect(() => {
		if (!draw || !size.width) return;
		const dense = Math.min(devicePixelRatio, 2);
		draw({ corners, pixels, cape, yaw, pitch, grid: !!onpaint }, size.width * dense, size.height * dense);
	});

	let action: 'paint' | 'turn' | null = null;
	let last = { x: 0, y: 0 };
	function under(e: PointerEvent) {
		const { left, top, width, height } = canvas.getBoundingClientRect();
		const unit = (2 * HALF) / height;
		const x = (e.clientX - left - width / 2) * unit;
		const y = (top + height / 2 - e.clientY) * unit;
		return pick(boxes(slim), rotation(yaw, pitch), x, y, { hidden, layer });
	}
	function down(e: PointerEvent) {
		if (action) return;
		canvas.setPointerCapture(e.pointerId);
		last = { x: e.clientX, y: e.clientY };
		const where = onpaint && !e.button && under(e);
		action = where ? 'paint' : 'turn';
		if (where) onpaint!(where, true);
	}
	function move(e: PointerEvent) {
		if (action === 'turn') tilt((e.clientX - last.x) / 100, (e.clientY - last.y) / 100);
		if (action === 'paint') {
			const where = under(e);
			if (where) onpaint!(where, false);
		}
		last = { x: e.clientX, y: e.clientY };
	}
	function up() {
		if (action === 'paint') ondone?.();
		action = null;
	}
	function tilt(x: number, y: number) {
		yaw += x;
		pitch = Math.max(-1.5, Math.min(1.5, pitch + y));
	}
	function key(e: KeyboardEvent) {
		const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
		if (!step) return;
		e.preventDefault();
		tilt(step[0]! / 5, step[1]! / 5);
	}
	/** Shows its back, where a cape is. */
	export function behind() {
		yaw = Math.PI - 0.5;
	}
	/** Faces the person again. */
	export function facing() {
		yaw = -0.5;
		pitch = 0.18;
	}
	/** Shows its other side. */
	export function around() {
		yaw += Math.PI;
	}
</script>

<!-- Screen readers hand the arrow keys to an application. -->
<!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role -->
<canvas
	bind:this={canvas}
	class={{ painting: !!onpaint }}
	role="application"
	aria-label="{label}. The arrow keys turn it."
	tabindex="0"
	onpointerdown={down}
	onpointermove={move}
	onpointerup={up}
	onpointercancel={up}
	oncontextmenu={(e) => onpaint && e.preventDefault()}
	onkeydown={key}
></canvas>
{#if failed}<p class="muted">This browser cannot show it in 3D.</p>{/if}

<style>
	canvas {
		display: block;
		width: 100%;
		height: var(--tall, 22rem);
		border-radius: 0.75rem;
		cursor: grab;
		/* A finger turns it from side to side; up and down still scrolls the page. */
		touch-action: pan-y;
	}
	canvas:active {
		cursor: grabbing;
	}
	.painting {
		cursor: crosshair;
		touch-action: none;
	}
	.painting:active {
		cursor: crosshair;
	}
</style>
