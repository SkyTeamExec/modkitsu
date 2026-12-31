// The shape of a player and where each side of it lies in the picture of a skin.
// A picture is 64 by 64 pixels of RGBA and is never changed: painting makes another one.

export const SIZE = 64;
export type Pixels = Uint8ClampedArray<ArrayBuffer>;
export type Colour = [number, number, number, number];
export type Texel = { x: number; y: number };
type Vector = readonly [number, number, number];
type Side = 'top' | 'bottom' | 'right' | 'front' | 'left' | 'back';
/** `from` is the corner of its first pixel; `across` and `down` lead along the picture. */
/** `skew` is how far the last corner is from where a parallelogram has it. */
export type Face = { side: Side; from: Vector; across: Vector; down: Vector; skew?: Vector } & Record<
	'u' | 'v' | 'w' | 'h',
	number
>;
export type Part = 'head' | 'body' | 'right arm' | 'left arm' | 'right leg' | 'left leg';
export type Box = { part: Part; layer: 0 | 1; faces: Face[] };

export const PARTS: Part[] = ['head', 'body', 'right arm', 'left arm', 'right leg', 'left leg'];

function box(part: Part, layer: 0 | 1, size: Vector, middle: Vector, u: number, v: number): Box {
	const [w, h, d] = size;
	const grow = layer && (part === 'head' ? 0.5 : 0.25);
	const [W, H, D] = [w + 2 * grow, h + 2 * grow, d + 2 * grow];
	const face = (side: Side, at: number[], from: Vector, across: Vector, down: Vector): Face => ({
		...{ side, across, down, u: u + at[0]!, v: v + at[1]!, w: at[2]!, h: at[3]! },
		from: [middle[0] + from[0] / 2, middle[1] + from[1] / 2, middle[2] + from[2] / 2]
	});
	return {
		part,
		layer,
		// It looks at us, so its right is at our left.
		faces: [
			face('top', [d, 0, w, d], [-W, H, -D], [W, 0, 0], [0, 0, D]),
			face('bottom', [d + w, 0, w, d], [-W, -H, -D], [W, 0, 0], [0, 0, D]),
			face('right', [0, d, d, h], [-W, H, -D], [0, 0, D], [0, -H, 0]),
			face('front', [d, d, w, h], [-W, H, D], [W, 0, 0], [0, -H, 0]),
			face('left', [d + w, d, d, h], [W, H, D], [0, 0, -D], [0, -H, 0]),
			face('back', [2 * d + w, d, w, h], [W, H, -D], [-W, 0, 0], [0, -H, 0])
		]
	};
}

function build(slim: boolean): Box[] {
	const arm = slim ? 3 : 4;
	const parts: [Part, Vector, Vector, [number, number], [number, number]][] = [
		['head', [8, 8, 8], [0, 12, 0], [0, 0], [32, 0]],
		['body', [8, 12, 4], [0, 2, 0], [16, 16], [16, 32]],
		['right arm', [arm, 12, 4], [-4 - arm / 2, 2, 0], [40, 16], [40, 32]],
		['left arm', [arm, 12, 4], [4 + arm / 2, 2, 0], [32, 48], [48, 48]],
		['right leg', [4, 12, 4], [-2, -10, 0], [0, 16], [0, 32]],
		['left leg', [4, 12, 4], [2, -10, 0], [16, 48], [0, 48]]
	];
	return ([0, 1] as const).flatMap((layer) =>
		parts.map(([part, size, middle, ...at]) => box(part, layer, size, middle, ...at[layer]))
	);
}
const [wide, thin] = [build(false), build(true)];
/** The inner layer first. */
export const boxes = (slim: boolean) => (slim ? thin : wide);

/** A cape is half as high as a skin, and lies under it where both are one picture. */
export const CAPE = SIZE / 2;
/** It hangs from the shoulders with its front to the outside, a little away from the legs. */
export const cape: Face[] = (() => {
	const [s, c] = [Math.sin(0.18), Math.cos(0.18)];
	const hang = ([x, y, z]: Vector): Vector => [-x, y * c + z * s, y * s - z * c];
	return box('body', 0, [10, 16, 1], [0, -8, 0.5], 0, SIZE).faces.map((face) => {
		const [x, y, z] = hang(face.from);
		return { ...face, from: [x, y + 8, z - 2.3], across: hang(face.across), down: hang(face.down) };
	});
})();

/** Turned by `yaw`, then tipped by `pitch`: rows of the matrix. */
export function rotation(yaw: number, pitch: number): [Vector, Vector, Vector] {
	const [s, c, t, p] = [Math.sin(yaw), Math.cos(yaw), Math.sin(pitch), Math.cos(pitch)];
	return [
		[c, 0, s],
		[t * s, p, -t * c],
		[-p * s, t, p * c]
	];
}

const dot = (a: Vector, b: Vector) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
const minus = (a: Vector, b: Vector): Vector => [a[0] - b[0], a[1] - b[1], a[2] - b[2]];

/** The pixel of a layer that is seen at a place, in units of the model from its middle. */
export function pick(
	all: Box[],
	[right, up, near]: ReturnType<typeof rotation>,
	x: number,
	y: number,
	{ hidden, layer }: { hidden: ReadonlySet<string>; layer: 0 | 1 }
): Texel | null {
	// Everybody looks along the same line; a point on it, far in front.
	const eye = [0, 1, 2].map((n) => right[n]! * x + up[n]! * y + near[n]! * 99) as unknown as Vector;
	let best = Infinity;
	let found: Texel | null = null;
	for (const { faces, part, layer: own } of all) {
		if (own !== layer || hidden.has(part)) continue;
		for (const { from, across, down, u, v, w, h } of faces) {
			const normal: Vector = [
				down[1] * across[2] - down[2] * across[1],
				down[2] * across[0] - down[0] * across[2],
				down[0] * across[1] - down[1] * across[0]
			];
			const slope = dot(normal, near);
			if (Math.abs(slope) < 1e-6) continue;
			const far = dot(normal, minus(eye, from)) / slope;
			if (far >= best) continue;
			const hit = minus(minus(eye, [near[0] * far, near[1] * far, near[2] * far]), from);
			const a = dot(hit, across) / dot(across, across);
			const b = dot(hit, down) / dot(down, down);
			if (a < 0 || a >= 1 || b < 0 || b >= 1) continue;
			best = far;
			found = { x: u + Math.floor(a * w), y: v + Math.floor(b * h) };
		}
	}
	return found;
}

/** Which side of which part a pixel belongs to. */
export function spot(x: number, y: number, slim: boolean): { box: Box; face: Face } | null {
	for (const box of boxes(slim))
		for (const face of box.faces)
			if (x >= face.u && x < face.u + face.w && y >= face.v && y < face.v + face.h) return { box, face };
	return null;
}

const swap = (name: string) => name.replace(/right|left/, (side) => (side === 'left' ? 'right' : 'left'));

/** The same place on the other side of the body. */
export function mirrored(x: number, y: number, slim: boolean): Texel | null {
	const here = spot(x, y, slim);
	if (!here) return null;
	const { box, face } = here;
	const twin = boxes(slim).find((b) => b.layer === box.layer && b.part === swap(box.part))!;
	const { u, v } = twin.faces.find((f) => f.side === swap(face.side))!;
	return { x: u + face.w - 1 - (x - face.u), y: v + y - face.v };
}

/** Skins from before 2014 are half as high and have one arm and one leg for both sides. */
export function modern(pixels: Pixels): Pixels {
	if (pixels.length === SIZE * SIZE * 4) return pixels;
	const made = new Uint8ClampedArray(SIZE * SIZE * 4);
	made.set(pixels);
	for (const { part, layer, faces } of boxes(false))
		if (!layer && part.startsWith('left'))
			for (const { u, v, w, h } of faces)
				for (let x = u; x < u + w; x++)
					for (let y = v; y < v + h; y++) {
						const from = mirrored(x, y, false)!;
						const at = (from.y * SIZE + from.x) * 4;
						made.set(pixels.subarray(at, at + 4), (y * SIZE + x) * 4);
					}
	return made;
}

/** Slim arms leave the last two columns of the wide ones empty. */
export function isSlim(pixels: Pixels): boolean {
	for (let y = 20; y < 32; y++)
		for (let x = 54; x < 56; x++) if (pixels[(y * SIZE + x) * 4 + 3]! > NOISE) return false;
	return true;
}

/** Browsers that guard against being recognised change what is read from a canvas by a little. */
const NOISE = 4;
/** Two pictures nobody can tell apart. */
export function alike(a: Pixels, b: Pixels): boolean {
	if (a.length !== b.length) return false;
	for (let n = 0; n < a.length; n += 4) {
		// What cannot be seen may have any colour.
		if (a[n + 3]! <= NOISE && b[n + 3]! <= NOISE) continue;
		for (let i = n; i < n + 4; i++) if (Math.abs(a[i]! - b[i]!) > NOISE) return false;
	}
	return true;
}

export function paint(pixels: Pixels, where: Texel[], colour: Colour): Pixels {
	const made = pixels.slice();
	for (const { x, y } of where) made.set(colour, (y * SIZE + x) * 4);
	return made;
}

export const colourAt = (pixels: Pixels, { x, y }: Texel) =>
	[...pixels.subarray((y * SIZE + x) * 4, (y * SIZE + x) * 4 + 4)] as Colour;

/** All pixels of one colour that touch each other, on one side of one part. */
export function fill(pixels: Pixels, start: Texel, slim: boolean): Texel[] {
	const face = spot(start.x, start.y, slim)?.face;
	if (!face) return [];
	const same = String(colourAt(pixels, start));
	const seen = new Set<number>();
	const found: Texel[] = [];
	const next = [start];
	for (let t = next.pop(); t; t = next.pop()) {
		const { x, y } = t;
		const key = y * SIZE + x;
		if (x < face.u || x >= face.u + face.w || y < face.v || y >= face.v + face.h || seen.has(key)) continue;
		seen.add(key);
		if (String(colourAt(pixels, t)) !== same) continue;
		found.push(t);
		next.push({ x: x + 1, y }, { x: x - 1, y }, { x, y: y + 1 }, { x, y: y - 1 });
	}
	return found;
}

export const hex = ([r, g, b]: Colour) =>
	'#' + [r, g, b].map((n) => n.toString(16).padStart(2, '0')).join('');
export const unhex = (text: string): Colour => [
	...([1, 3, 5].map((n) => parseInt(text.slice(n, n + 2), 16)) as [number, number, number]),
	255
];

/** The cape one can begin with: a fox's face on a coat, like our skin. Drawn here, taken from nowhere. */
export function foxCape(): Pixels {
	const inks = { '.': '#3a4663', o: '#f2701d', d: '#c9520a', w: '#fff1d6', e: '#13232b', s: '#2f7f8c' };
	const rows = [
		...['ssssssssss', '..........', '..........', '.oo....oo.', '.odo..odo.', '.oooooooo.', '.oooooooo.'],
		...['.oeooooeo.', '.wwooooww.', '..wwwwww..', '...weew...', '....ww....', '..........', '..........'],
		...['ssssssssss', 'ssssssssss']
	];
	let pixels: Pixels = new Uint8ClampedArray(SIZE * CAPE * 4);
	for (const { side, u, v, w, h } of cape)
		for (let x = 0; x < w; x++)
			for (let y = 0; y < h; y++) {
				// The sides go on as the edge of the front does.
				const ink = side === 'front' ? rows[y]![x]! : h > 1 ? rows[y]![0]! : 's';
				pixels = paint(pixels, [{ x: u + x, y: v - SIZE + y }], unhex(inks[ink as keyof typeof inks]));
			}
	return pixels;
}

/** The colours a skin has most of. */
export function colours(pixels: Pixels, most: number): string[] {
	const count = new Map<string, number>();
	for (let n = 0; n < pixels.length; n += 4) {
		if (pixels[n + 3]! < 255) continue;
		const name = hex([pixels[n]!, pixels[n + 1]!, pixels[n + 2]!, 255]);
		count.set(name, (count.get(name) ?? 0) + 1);
	}
	return [...count]
		.sort((a, b) => b[1] - a[1])
		.slice(0, most)
		.map(([name]) => name);
}

/** The skin one begins with: ours, a fox with a scarf. Drawn here, taken from nowhere. */
export function fox(): Pixels {
	const [fur, dark, cream, scarf, coat, boot, eye] = [
		...['#f2701d', '#c9520a', '#fff1d6', '#2f7f8c', '#3a4663', '#1f2638', '#13232b']
	].map(unhex) as [Colour, Colour, Colour, Colour, Colour, Colour, Colour];
	let pixels: Pixels = new Uint8ClampedArray(SIZE * SIZE * 4);
	const area = (
		layer: 0 | 1,
		part: string,
		side: Side | '',
		colour: Colour,
		rows = [0, 99],
		columns = [0, 99]
	) => {
		const where: Texel[] = [];
		for (const b of wide)
			if (b.layer === layer && b.part.endsWith(part))
				for (const f of b.faces)
					if (side ? f.side === side : f.side !== 'top' && f.side !== 'bottom')
						for (let i = columns[0]!; i < Math.min(f.w, columns[1]!); i++)
							for (let j = rows[0]!; j < Math.min(f.h, rows[1]!); j++) where.push({ x: f.u + i, y: f.v + j });
		pixels = paint(pixels, where, colour);
	};
	for (const [part, colour] of [
		['head', fur],
		['body', coat],
		['arm', coat],
		['leg', fur]
	] as const)
		for (const side of ['', 'top', 'bottom'] as const) area(0, part, side, colour);
	area(0, 'head', 'front', cream, [5, 8]);
	area(0, 'head', 'front', cream, [4, 5], [0, 2]);
	area(0, 'head', 'front', cream, [4, 5], [6, 8]);
	area(0, 'head', 'front', eye, [3, 5], [1, 2]);
	area(0, 'head', 'front', eye, [3, 5], [6, 7]);
	area(0, 'head', 'front', eye, [5, 6], [3, 5]);
	area(0, 'head', 'back', dark, [5, 8]);
	area(0, 'body', '', scarf, [0, 2]);
	area(0, 'body', 'front', cream, [2, 7], [3, 5]);
	area(0, 'arm', '', fur, [8, 10]);
	area(0, 'arm', '', boot, [10, 12]);
	area(0, 'arm', 'bottom', boot);
	area(0, 'leg', '', boot, [7, 12]);
	area(0, 'leg', 'bottom', boot);
	area(1, 'head', 'top', dark, [3, 5], [0, 2]);
	area(1, 'head', 'top', dark, [3, 5], [6, 8]);
	area(1, 'body', 'front', scarf, [1, 5], [5, 7]);
	return pixels;
}
