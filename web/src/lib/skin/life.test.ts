import { expect, test } from 'bun:test';
import { cornersOf, HALF } from './gl.ts';
import { Life, type Act } from './life.ts';
import { posed, still } from './pose.ts';
import { boxes, cape, type Box, type Face } from './skin.ts';

const all = boxes(false);
const points = (faces: Face[]) => {
	const flat = cornersOf(faces);
	return Array.from({ length: flat.length / 10 }, (_, i) => flat.slice(i * 10, i * 10 + 3));
};
const of = (part: Box['part']) => all.filter((b) => b.part === part && !b.layer);
const most = (faces: Face[], axis: number) => Math.max(...points(faces).map((p) => p[axis]!));
const least = (faces: Face[], axis: number) => Math.min(...points(faces).map((p) => p[axis]!));
/** Chance that is the same each time. */
const dice = (seed: number) => () => (seed = (seed * 16807) % 2147483647) / 2147483647;

test('a still player is as it was built', () => {
	const built = points(all.flatMap((b) => b.faces));
	points(posed(all, still())).forEach((p, i) => p.forEach((n, j) => expect(n).toBeCloseTo(built[i]![j]!)));
});

test('a bent arm stays in one piece and brings the hand forwards', () => {
	const pose = still();
	pose['right arm'][3] = 1.4;
	const arm = posed(of('right arm'), pose);
	const halves = arm.filter((f) => f.side === 'right');
	const edge = ([x, y, z]: readonly number[]) => [x, y, z].map((n) => n!.toFixed(4)).join();
	const [upper, lower] = halves.map((f) => points([f]).map(edge));
	expect(upper!.filter((p) => lower!.includes(p)).length).toBeGreaterThan(1);
	expect(most(arm, 2)).toBeGreaterThan(5);
});

test('the feet stay on the ground while the hips move', () => {
	const pose = still();
	pose.whole = [0, 1.5, 0];
	const soles = () => points(posed(of('right leg'), pose).filter((f) => f.side === 'bottom'));
	const middle = (axis: number) => soles().reduce((sum, p) => sum + p[axis]!, 0) / 6;
	expect(middle(1)).toBeCloseTo(-16);
	pose.whole = [1, 0, 0];
	expect(middle(0)).toBeCloseTo(-2, 1);
});

test('it lives, and never leaves the picture', () => {
	for (const seed of [1, 7, 42]) {
		const life = new Life(dice(seed));
		const seen = new Set<string>();
		let reach = 0;
		for (let t = 0; t < 45; t += 0.05) {
			const faces = posed(all, life.step(0.05, t > 30 ? 8 : 0), cape);
			seen.add(faces[0]!.from.map((n) => n.toFixed(1)).join());
			reach = Math.max(reach, most(faces, 1), -least(faces, 1));
		}
		expect(reach).toBeLessThan(HALF);
		expect(seen.size).toBeGreaterThan(50);
	}
});

test('it does what it is asked to at once, and waits when a page was away', () => {
	const act = (name: Act, seconds: number) => {
		const life = new Life(dice(3));
		life.play(name);
		let pose = life.step(1 / 60);
		for (let t = 0; t < seconds; t += 1 / 60) pose = life.step(1 / 60);
		return pose;
	};
	expect(most(posed(of('right arm'), act('wave', 1)), 1)).toBeGreaterThan(12);
	expect(act('hop', 0.45).whole[2]).toBeGreaterThan(1);
	const life = new Life(dice(3));
	expect(
		posed(all, life.step(600))
			.flatMap((f) => [...f.from])
			.every(Number.isFinite)
	).toBe(true);
});

test('it looks at the pointer', () => {
	const life = new Life(dice(5));
	life.look = { turn: 0.8, down: 0 };
	let pose = life.step(1 / 60);
	for (let t = 0; t < 1.2; t += 1 / 60) pose = life.step(1 / 60);
	expect(pose.head[1]).toBeGreaterThan(0.5);
});
