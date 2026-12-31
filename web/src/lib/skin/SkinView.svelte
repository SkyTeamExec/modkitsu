<script lang="ts">
	import { untrack } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { cornersOf, HALF, painter } from './gl.ts';
	import { Life } from './life.ts';
	import { posed, still } from './pose.ts';
	import { boxes, cape as cloth, pick, rotation, type Pixels, type Texel } from './skin.ts';
	// A player in 3D that lives while it is seen, and can be turned.
	type Props = {
		pixels: Pixels;
		slim: boolean;
		cape?: Pixels | undefined;
		label: string;
		/** Parts that are not shown. */
		hidden?: ReadonlySet<string>;
		outer?: boolean;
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
		layer = 0,
		onpaint,
		ondone
	}: Props = $props();

	let canvas: HTMLCanvasElement;
	const [FRONT, BACK] = [-0.5, Math.PI - 0.5];
	let yaw = $state(FRONT);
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
		const sight = new IntersectionObserver(([entry]) => (seen = !!entry?.isIntersecting));
		sight.observe(canvas);
		const old = canvas;
		return () => {
			watch.disconnect();
			sight.disconnect();
			old.removeEventListener('webglcontextlost', lost);
			old.removeEventListener('webglcontextrestored', prepare);
			untrack(() => draw)?.drop();
		};
	});

	/** Where it turns to, unless it is held, and how fast it was let go. */
	let goal = FRONT;
	let spin = 0;
	let held = false;
	let returning: ReturnType<typeof setTimeout> | undefined;
	/** The same way round as `to`, but the shortest way there. */
	function turnTo(to: number) {
		clearTimeout(returning);
		spin = 0;
		goal = to + Math.round((yaw - to) / (2 * Math.PI)) * 2 * Math.PI;
		if (!alive) yaw = goal;
	}

	// Whoever asked for less motion sees it stand, and so does whoever paints: a pixel is found on the
	// player as built.
	const calm = new MediaQuery('(prefers-reduced-motion: reduce)');
	let seen = $state(false);
	let alive = $derived(!onpaint && !calm.current);
	const life = new Life();
	let pose = $state.raw(still());
	$effect(() => {
		if (!alive) return void (pose = still());
		if (!seen) return;
		let last = performance.now();
		// A hidden page asks for no frames, so then it rests.
		let frame = requestAnimationFrame(function step(now) {
			const dt = Math.min(0.1, Math.max(0, now - last) / 1000);
			last = now;
			const before = yaw;
			if (!held) {
				goal += spin * dt;
				spin *= Math.exp(-2.5 * dt);
				yaw += (goal + 0.12 * Math.sin(now / 2600) - yaw) * (1 - Math.exp(-6 * dt));
			}
			pose = life.step(dt, held ? spin : (yaw - before) / (dt || 1));
			frame = requestAnimationFrame(step);
		});
		return () => cancelAnimationFrame(frame);
	});
	/** It looks after the mouse, wherever that is, as long as it can see it. */
	function follow(e: PointerEvent) {
		if (e.pointerType !== 'mouse') return;
		const { left, top, width, height } = canvas.getBoundingClientRect();
		const away = Math.atan2(Math.sin(yaw), Math.cos(yaw));
		const [x, y] = [e.clientX - left - width / 2, e.clientY - top - height / 4];
		life.look =
			Math.abs(away) > 1.4 ? undefined : { turn: Math.atan2(x, 400) - away, down: Math.atan2(y, 500) };
	}

	// Another skin or cape is shown off; the first is just there.
	let had: { pixels: Pixels; cape: Pixels | undefined } | undefined;
	$effect(() => {
		const now = { pixels, cape };
		untrack(() => {
			if (had && had.pixels !== now.pixels) life.play('hop');
			if (had && now.cape && had.cape !== now.cape) {
				turnTo(BACK);
				returning = setTimeout(() => turnTo(FRONT), 2800);
			}
			had = now;
		});
	});
	$effect(() => () => clearTimeout(returning));

	let corners = $derived(
		cornersOf(
			posed(
				boxes(slim).filter((b) => !hidden.has(b.part) && (outer || !b.layer)),
				pose,
				cape ? cloth : []
			)
		)
	);
	$effect(() => {
		if (!draw || !size.width) return;
		const dense = Math.min(devicePixelRatio, 2);
		draw({ corners, pixels, cape, yaw, pitch, grid: !!onpaint }, size.width * dense, size.height * dense);
	});

	let action: 'paint' | 'turn' | null = null;
	let last = { x: 0, y: 0, at: 0 };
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
		last = { x: e.clientX, y: e.clientY, at: e.timeStamp };
		const where = onpaint && !e.button && under(e);
		action = where ? 'paint' : 'turn';
		if (!where) {
			clearTimeout(returning);
			held = true;
			spin = 0;
		}
		if (where) onpaint!(where, true);
	}
	function move(e: PointerEvent) {
		if (action === 'turn') {
			const by = (e.clientX - last.x) / 100;
			tilt(by, (e.clientY - last.y) / 100);
			spin = 0.6 * spin + 0.4 * (by / Math.max(0.008, (e.timeStamp - last.at) / 1000));
		}
		if (action === 'paint') {
			const where = under(e);
			if (where) onpaint!(where, false);
		}
		last = { x: e.clientX, y: e.clientY, at: e.timeStamp };
	}
	function up(e: PointerEvent) {
		if (action === 'paint') ondone?.();
		// Held still before it was let go: it stays.
		if (!alive || e.timeStamp - last.at > 90) spin = 0;
		spin = Math.max(-12, Math.min(12, spin));
		held = false;
		action = null;
	}
	function tilt(x: number, y: number) {
		yaw += x;
		goal = yaw;
		pitch = Math.max(-1.5, Math.min(1.5, pitch + y));
	}
	function key(e: KeyboardEvent) {
		if (alive && (e.key === 'Enter' || e.key === ' ')) {
			e.preventDefault();
			return life.play('wave');
		}
		const step = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
		if (!step) return;
		e.preventDefault();
		tilt(step[0]! / 5, step[1]! / 5);
	}
	/** Shows its back, where a cape is. */
	export const behind = () => turnTo(BACK);
	/** Faces the person again. */
	export function facing() {
		turnTo(FRONT);
		pitch = 0.18;
	}
	/** Shows its other side. */
	export const around = () => turnTo(yaw + Math.PI);
	/** It is glad. */
	export const cheer = () => life.play('cheer');
</script>

<svelte:window onpointermove={alive && seen ? follow : undefined} />
<svelte:document onpointerleave={() => (life.look = undefined)} />
<!-- Screen readers hand the arrow keys to an application. -->
<!-- svelte-ignore a11y_no_interactive_element_to_noninteractive_role -->
<canvas
	bind:this={canvas}
	class={{ painting: !!onpaint }}
	role="application"
	aria-label="{label}. The arrow keys turn it{alive ? ', and Enter makes it wave' : ''}."
	tabindex="0"
	onpointerdown={down}
	onpointermove={move}
	onpointerup={up}
	onpointercancel={up}
	oncontextmenu={(e) => onpaint && e.preventDefault()}
	ondblclick={() => !onpaint && facing()}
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
