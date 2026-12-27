import { expect, test } from 'bun:test';
import {
	boxes,
	CAPE,
	cape,
	colours,
	fill,
	fox,
	foxCape,
	isSlim,
	mirrored,
	modern,
	paint,
	pick,
	rotation,
	SIZE,
	spot
} from './skin.ts';

const at = (pixels: Uint8ClampedArray, x: number, y: number) => [
	...pixels.slice((y * SIZE + x) * 4, (y * SIZE + x) * 4 + 4)
];
const all = { hidden: new Set<string>(), layer: 0 as const };

test('no two faces share a pixel, and all lie in the picture', () => {
	for (const slim of [true, false]) {
		const seen = new Set<string>();
		for (const box of boxes(slim))
			for (const { u, v, w, h } of box.faces)
				for (let x = u; x < u + w; x++)
					for (let y = v; y < v + h; y++) {
						expect(x < SIZE && y < SIZE && !seen.has(`${x},${y}`)).toBe(true);
						seen.add(`${x},${y}`);
					}
		// What the format uses: both layers of head, body, arms and legs.
		const arm = slim ? 2 * (3 * 12 + 4 * 12 + 3 * 4) : 2 * (4 * 12 + 4 * 12 + 4 * 4);
		expect(seen.size).toBe(2 * (6 * 64 + 2 * (8 * 12 + 4 * 12 + 8 * 4) + 2 * arm + 2 * 224));
	}
});

test('a look from the front meets the face, the chest and the arm of the right hand', () => {
	const front = rotation(0, 0);
	// Its right eye is at the left of whoever looks at it.
	expect(pick(boxes(false), front, -2.5, 11.5, all)).toEqual({ x: 9, y: 12 });
	expect(pick(boxes(false), front, 0.5, 7.5, all)).toEqual({ x: 24, y: 20 });
	expect(pick(boxes(false), front, -7.5, 7.5, all)).toEqual({ x: 44, y: 20 });
	expect(pick(boxes(true), front, -7.5, 7.5, all)).toBeNull();
	expect(pick(boxes(false), front, 20, 0, all)).toBeNull();
	expect(pick(boxes(false), front, 0.5, 7.5, { ...all, hidden: new Set(['body']) })).toBeNull();
	expect(pick(boxes(false), front, -2.5, 11.5, { ...all, layer: 1 })).toEqual({ x: 41, y: 12 });
});

test('from behind and from above it meets the back and the top', () => {
	// Half a turn puts its left at the left of whoever looks.
	expect(pick(boxes(false), rotation(Math.PI, 0), -3.5, 15.5, all)).toEqual({ x: 24, y: 8 });
	expect(pick(boxes(false), rotation(0, Math.PI / 2), -3.5, -3.5, all)).toEqual({ x: 8, y: 7 });
});

test('the mirror changes sides, and twice is back', () => {
	expect(mirrored(9, 12, false)).toEqual({ x: 14, y: 12 }); // the other eye
	expect(mirrored(44, 20, false)).toEqual({ x: 39, y: 52 }); // the other arm, its outer edge
	expect(mirrored(0, 0, false)).toBeNull(); // no part of the body
	for (const slim of [true, false])
		for (let x = 0; x < SIZE; x++)
			for (let y = 0; y < SIZE; y++) {
				const there = mirrored(x, y, slim);
				if (there) expect(mirrored(there.x, there.y, slim)).toEqual({ x, y });
			}
});

test('an old skin gets its left arm and leg from the right ones', () => {
	const old = new Uint8ClampedArray(SIZE * 32 * 4);
	old.set([1, 2, 3, 255], (20 * SIZE + 44) * 4);
	const made = modern(old);
	expect(made.length).toBe(SIZE * SIZE * 4);
	expect(at(made, 44, 20)).toEqual([1, 2, 3, 255]);
	expect(at(made, 39, 52)).toEqual([1, 2, 3, 255]);
	expect(modern(made)).toBe(made);
});

test('a cape hangs behind the body, its front to the outside, and ours fills it', () => {
	const pixels = foxCape();
	expect(pixels.length).toBe(SIZE * CAPE * 4);
	for (const { side, from, across, down, u, v, w, h } of cape) {
		for (const [a, b] of [
			[0, 0],
			[1, 0],
			[0, 1],
			[1, 1]
		] as const) {
			// Behind the outer layer of the body, and off the ground.
			expect(from[2] + a * across[2] + b * down[2]).toBeLessThan(-2.25);
			expect(from[1] + a * across[1] + b * down[1]).toBeGreaterThan(-16);
		}
		const outwards = across[0] * down[1] - across[1] * down[0];
		if (side === 'front') expect(outwards).toBeGreaterThan(0);
		for (let x = u; x < u + w; x++)
			for (let y = v - SIZE; y < v - SIZE + h; y++) expect(at(pixels, x, y)[3]).toBe(255);
	}
	expect(cape.find((f) => f.side === 'front')).toMatchObject({ u: 1, v: SIZE + 1, w: 10, h: 16 });
});

test('painting leaves the old picture alone, and filling stays on its face', () => {
	const before = fox();
	const after = paint(before, [{ x: 9, y: 12 }], [9, 8, 7, 255]);
	expect(at(after, 9, 12)).toEqual([9, 8, 7, 255]);
	expect(at(before, 9, 12)).not.toEqual([9, 8, 7, 255]);
	const blank = new Uint8ClampedArray(SIZE * SIZE * 4);
	expect(fill(blank, { x: 20, y: 20 }, false).length).toBe(8 * 12);
	expect(
		fill(
			paint(
				blank,
				[21, 22].map((x) => ({ x, y: 20 })),
				[1, 1, 1, 255]
			),
			{ x: 21, y: 20 },
			false
		).length
	).toBe(2);
	expect(spot(20, 20, false)?.box.part).toBe('body');
});

test('our own skin is whole, and tells its model', () => {
	const skin = fox();
	for (const box of boxes(false).filter((b) => !b.layer))
		for (const { u, v, w, h } of box.faces)
			for (let x = u; x < u + w; x++) for (let y = v; y < v + h; y++) expect(at(skin, x, y)[3]).toBe(255);
	expect(isSlim(skin)).toBe(false);
	const slim = skin.slice();
	for (let y = 20; y < 32; y++) slim.fill(0, (y * SIZE + 54) * 4, (y * SIZE + 56) * 4);
	expect(isSlim(slim)).toBe(true);
	expect(colours(skin, 3).length).toBe(3);
	expect(colours(skin, 3)[0]).toMatch(/^#[0-9a-f]{6}$/);
});
