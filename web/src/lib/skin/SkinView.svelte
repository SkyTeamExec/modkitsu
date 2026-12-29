<script lang="ts">
	import { boxes, CAPE, cape as cloth, pick, rotation, SIZE, type Pixels, type Texel } from './skin.ts';
	// A player in 3D. It draws only when something changed, so that it costs nothing to look at.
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

	const HALF = 18; // of the height that is seen, in pixels of the model
	const light = { top: 1, front: 0.96, back: 0.9, right: 0.84, left: 0.84, bottom: 0.66 };
	let canvas: HTMLCanvasElement;
	let yaw = $state(-0.5);
	let pitch = $state(0.18);
	let size = $state({ width: 0, height: 0 });
	let failed = $state(false);
	let gl = $state.raw<WebGLRenderingContext | null>(null);
	let turn: WebGLUniformLocation | null;
	let scale: WebGLUniformLocation | null;
	let grid: WebGLUniformLocation | null;

	function prepare() {
		const made = canvas.getContext('webgl', { alpha: true, premultipliedAlpha: false });
		if (!made) return void (failed = true);
		const program = made.createProgram();
		for (const [type, code] of [
			[
				made.VERTEX_SHADER,
				`attribute vec3 place; attribute vec3 look; attribute vec4 edge;
				uniform mat3 turn; uniform vec2 scale; varying vec3 at; varying vec4 within;
				void main() { vec3 p = place * turn; gl_Position = vec4(p.xy * scale, -p.z / 60.0, 1.0); at = look; within = edge; }`
			],
			[
				made.FRAGMENT_SHADER,
				`precision mediump float; uniform sampler2D skin; uniform float grid; varying vec3 at; varying vec4 within;
				void main() { vec2 spot = clamp(at.xy, within.xy, within.zw);
				vec4 c = texture2D(skin, spot / vec2(64.0, 96.0)); if (c.a < 0.02) discard;
				float odd = mod(floor(spot.x) + floor(spot.y), 2.0);
				gl_FragColor = vec4(mix(c.rgb, vec3(0.5), odd * grid) * at.z, c.a); }`
			]
		] as const) {
			const shader = made.createShader(type)!;
			made.shaderSource(shader, code);
			made.compileShader(shader);
			made.attachShader(program, shader);
		}
		made.linkProgram(program);
		if (!made.getProgramParameter(program, made.LINK_STATUS)) return void (failed = !made.isContextLost());
		made.useProgram(program);
		made.bindBuffer(made.ARRAY_BUFFER, made.createBuffer());
		for (const [name, many, start] of [
			['place', 3, 0],
			['look', 3, 12],
			['edge', 4, 24]
		] as const) {
			const where = made.getAttribLocation(program, name);
			made.enableVertexAttribArray(where);
			made.vertexAttribPointer(where, many, made.FLOAT, false, 40, start);
		}
		made.bindTexture(made.TEXTURE_2D, made.createTexture());
		for (const [name, value] of [
			[made.TEXTURE_MIN_FILTER, made.NEAREST],
			[made.TEXTURE_MAG_FILTER, made.NEAREST],
			[made.TEXTURE_WRAP_S, made.CLAMP_TO_EDGE],
			[made.TEXTURE_WRAP_T, made.CLAMP_TO_EDGE]
		] as const)
			made.texParameteri(made.TEXTURE_2D, name, value);
		made.enable(made.DEPTH_TEST);
		made.enable(made.BLEND);
		made.blendFuncSeparate(made.SRC_ALPHA, made.ONE_MINUS_SRC_ALPHA, made.ONE, made.ONE_MINUS_SRC_ALPHA);
		turn = made.getUniformLocation(program, 'turn');
		scale = made.getUniformLocation(program, 'scale');
		grid = made.getUniformLocation(program, 'grid');
		gl = made;
	}
	$effect(() => {
		prepare();
		// Graphics drivers restart now and then.
		const lost = (e: Event) => (e.preventDefault(), (gl = null));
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
			// A page may only have a few of these, and they are not given back by themselves.
			gl?.getExtension('WEBGL_lose_context')?.loseContext();
		};
	});

	let corners = $derived(
		boxes(slim)
			.filter((b) => !hidden.has(b.part) && (outer || !b.layer))
			.flatMap(({ faces }) => faces)
			.concat(cape ? cloth : [])
			.flatMap(({ from, across, down, u, v, w, h, side }) =>
				(
					[
						[0, 0],
						[1, 0],
						[0, 1],
						[0, 1],
						[1, 0],
						[1, 1]
					] as const
				).flatMap(([a, b]) => [
					...from.map((n, i) => n + a * across[i]! + b * down[i]!),
					...[u + a * w, v + b * h, light[side]],
					// Smoothed edges ask a little beyond the face, where the picture shows something else.
					...[u + 0.1, v + 0.1, u + w - 0.1, v + h - 0.1]
				])
			)
	);
	$effect(() => {
		if (!gl || !size.width) return;
		const dense = Math.min(devicePixelRatio, 2);
		canvas.width = size.width * dense;
		canvas.height = size.height * dense;
		gl.viewport(0, 0, canvas.width, canvas.height);
		gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(corners), gl.DYNAMIC_DRAW);
		const [kind, bytes] = [gl.RGBA, gl.UNSIGNED_BYTE];
		gl.texImage2D(gl.TEXTURE_2D, 0, kind, SIZE, SIZE + CAPE, 0, kind, bytes, null);
		gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, SIZE, SIZE, kind, bytes, new Uint8Array(pixels));
		if (cape) gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, SIZE, SIZE, CAPE, kind, bytes, new Uint8Array(cape));
		// Columns of its transpose, which `place * turn` undoes.
		gl.uniformMatrix3fv(turn, false, rotation(yaw, pitch).flat());
		gl.uniform2f(scale, size.height / size.width / HALF, 1 / HALF);
		gl.uniform1f(grid, onpaint ? 0.07 : 0);
		gl.clearColor(0, 0, 0, 0);
		gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
		gl.drawArrays(gl.TRIANGLES, 0, corners.length / 10);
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
