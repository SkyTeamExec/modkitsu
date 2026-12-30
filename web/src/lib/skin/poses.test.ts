import { expect, test } from 'bun:test';
import { MOTIONS, posed } from './poses.ts';
import { boxes, type Box, type Face } from './skin.ts';

const all = boxes(false);
const corners = (faces: Face[]) =>
	faces.flatMap(({ from, across, down }) =>
		[0, 1].flatMap((a) => [0, 1].map((b) => from.map((n, i) => n + a * across[i]! + b * down[i]!)))
	);
const of = (part: Box['part']) => all.filter((b) => b.part === part && !b.layer);
/** The highest a part reaches, and how far towards us. */
const reach = (part: Box['part'], motion: (typeof MOTIONS)[number][0], t: number, axis: number) =>
	Math.max(...corners(posed(of(part), motion, t)).map((c) => c[axis]!));

test('standing is the player as built', () => {
	expect(posed(all, 'stand', 3)).toEqual(all.flatMap((b) => b.faces));
});

test('a wave lifts the right hand over the shoulder and leaves the left arm', () => {
	expect(reach('right arm', 'wave', 0, 1)).toBeGreaterThan(12);
	expect(reach('left arm', 'wave', 0, 1)).toBeCloseTo(8);
});

test('in a walk the legs take turns to lead', () => {
	const t = Math.PI / 10; // the longest step
	expect(Math.sign(reach('right leg', 'walk', t, 2) - reach('left leg', 'walk', t, 2))).toBe(
		-Math.sign(reach('right leg', 'walk', 3 * t, 2) - reach('left leg', 'walk', 3 * t, 2))
	);
});

test('every motion keeps every face its size', () => {
	const size = (f: Face) => [Math.hypot(...f.across), Math.hypot(...f.down)];
	for (const [motion] of MOTIONS)
		posed(all, motion, 0.7).forEach((face, i) => {
			const [w, h] = size(all.flatMap((b) => b.faces)[i]!);
			expect(size(face)[0]).toBeCloseTo(w!);
			expect(size(face)[1]).toBeCloseTo(h!);
		});
});
