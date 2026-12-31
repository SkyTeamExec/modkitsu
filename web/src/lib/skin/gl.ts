import { CAPE, rotation, SIZE, type Face, type Pixels } from './skin.ts';
// Draws a player with WebGL. A page may only have a few of these, so the small pictures share one.

export const HALF = 20; // of the height that is seen, in pixels of the model
const light = { top: 1, front: 0.96, back: 0.9, right: 0.84, left: 0.84, bottom: 0.66 };

/** Six corners of two triangles for every face: place, spot on the picture and light, and its bounds. */
export const cornersOf = (faces: Face[]) =>
	faces.flatMap(({ from, across, down, skew, u, v, w, h, side }) =>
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
			...from.map((n, i) => n + a * across[i]! + b * down[i]! + (skew ? a * b * skew[i]! : 0)),
			...[u + a * w, v + b * h, light[side]],
			// Smoothed edges ask a little beyond the face, where the picture shows something else.
			...[u + 0.1, v + 0.1, u + w - 0.1, v + h - 0.1]
		])
	);

export type Shot = {
	corners: number[];
	pixels: Pixels;
	cape?: Pixels | undefined;
	yaw: number;
	pitch: number;
	/** Shows where pixels begin. */
	grid?: boolean;
};

/** null if this browser cannot, or not right now. */
export function painter(canvas: HTMLCanvasElement) {
	const made = canvas.getContext('webgl', { alpha: true, premultipliedAlpha: false });
	if (!made) return null;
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
	if (!made.getProgramParameter(program, made.LINK_STATUS)) return null;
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
	const turn = made.getUniformLocation(program, 'turn');
	const scale = made.getUniformLocation(program, 'scale');
	const grid = made.getUniformLocation(program, 'grid');

	/** `width` and `height` are of the canvas as it is, whatever it was on the page. */
	const draw = (shot: Shot, width: number, height: number) => {
		canvas.width = width;
		canvas.height = height;
		made.viewport(0, 0, width, height);
		made.bufferData(made.ARRAY_BUFFER, new Float32Array(shot.corners), made.DYNAMIC_DRAW);
		const [kind, bytes] = [made.RGBA, made.UNSIGNED_BYTE];
		made.texImage2D(made.TEXTURE_2D, 0, kind, SIZE, SIZE + CAPE, 0, kind, bytes, null);
		made.texSubImage2D(made.TEXTURE_2D, 0, 0, 0, SIZE, SIZE, kind, bytes, new Uint8Array(shot.pixels));
		if (shot.cape)
			made.texSubImage2D(made.TEXTURE_2D, 0, 0, SIZE, SIZE, CAPE, kind, bytes, new Uint8Array(shot.cape));
		// Columns of its transpose, which `place * turn` undoes.
		made.uniformMatrix3fv(turn, false, rotation(shot.yaw, shot.pitch).flat());
		made.uniform2f(scale, height / width / HALF, 1 / HALF);
		made.uniform1f(grid, shot.grid ? 0.07 : 0);
		made.clearColor(0, 0, 0, 0);
		made.clear(made.COLOR_BUFFER_BIT | made.DEPTH_BUFFER_BIT);
		made.drawArrays(made.TRIANGLES, 0, shot.corners.length / 10);
	};
	// A page may only have a few of these, and they are not given back by themselves.
	const drop = () => made.getExtension('WEBGL_lose_context')?.loseContext();
	return Object.assign(draw, { drop, lost: () => made.isContextLost() });
}
