import { expect, test } from 'bun:test';
import { type Senses, startle, think, wake, type Fox } from './brain.ts';

/** The same dice every time. */
function dice(seed = 7) {
	return () => ((seed = (seed * 16807) % 2147483647) - 1) / 2147483646;
}
const calm: Senses = { from: 0, to: 1200, cursor: null, quiet: 0, typing: false, night: false };
function live(fox: Fox, seconds: number, senses: Partial<Senses> = {}, random = dice()) {
	const seen = new Set<string>();
	for (let t = 0; t < seconds; t += 0.1) {
		fox = think(fox, { ...calm, ...senses }, 0.1, random);
		seen.add(fox.act);
	}
	return { fox, seen };
}

test('left alone it does many things and never leaves its ground', () => {
	let fox = wake(600);
	const random = dice();
	const seen = new Set<string>();
	for (let t = 0; t < 900; t += 0.1) {
		fox = think(fox, { ...calm, quiet: 5 }, 0.1, random);
		seen.add(fox.act);
		expect(fox.x).toBeGreaterThanOrEqual(0);
		expect(fox.x).toBeLessThanOrEqual(1200);
		for (const need of Object.values(fox.needs)) {
			expect(need).toBeGreaterThanOrEqual(0);
			expect(need).toBeLessThanOrEqual(1);
		}
	}
	for (const act of ['walk', 'sit', 'sniff', 'sleep']) expect(seen).toContain(act);
	expect(seen.size).toBeGreaterThan(7);
	expect(seen).not.toContain('flee');
});

test('it runs from a hand that comes fast, away from it, and trusts a slow one', () => {
	const fast = think(wake(600), { ...calm, cursor: { x: 560, near: 60, speed: 2400 } }, 0.1, dice());
	expect(fast.act).toBe('flee');
	expect(fast.target).toBeGreaterThan(600);
	const { seen } = live(wake(600), 20, { cursor: { x: 560, near: 60, speed: 40 } });
	expect(seen).not.toContain('flee');
});

test('cornered at an edge it runs past instead of into the wall', () => {
	const fox = think(wake(1190), { ...calm, cursor: { x: 1100, near: 90, speed: 2400 } }, 0.1, dice());
	expect(fox.act).toBe('flee');
	expect(fox.target).toBeLessThan(1000);
});

test('a slow hand that keeps moving is something to hunt', () => {
	const playful = { ...wake(300), needs: { energy: 0.9, curiosity: 0.9, play: 1, fear: 0 } };
	const { seen } = live(playful, 40, { cursor: { x: 420, near: 130, speed: 250 } });
	expect(seen).toContain('stalk');
	expect(seen).toContain('pounce');
});

test('petting calms it, and a sleeper wakes gently', () => {
	const scared = { ...wake(300), needs: { energy: 0.5, curiosity: 0.5, play: 0.2, fear: 0.8 } };
	const petted = startle(scared, 'pet');
	expect(petted.act).toBe('happy');
	expect(live(petted, 3).fox.needs.fear).toBeLessThan(0.5);
	const asleep: Fox = { ...wake(300), act: 'sleep', left: 30 };
	expect(live(asleep, 5).fox.act).toBe('sleep');
	const { seen } = live(asleep, 6, { cursor: { x: 340, near: 60, speed: 60 } });
	expect(seen).toContain('stretch');
});

test('it watches somebody who writes, and is glad about a download', () => {
	expect(live(wake(300), 4, { typing: true }).seen).toContain('watch');
	expect(startle(wake(300), 'download').act).toBe('jump');
	expect(startle(wake(300), 'nothing').act).toBe('puzzled');
});

test('a tired one sleeps when nobody is there', () => {
	const tired = { ...wake(300), needs: { energy: 0.08, curiosity: 0.3, play: 0.1, fear: 0 } };
	expect(live(tired, 20, { quiet: 60 }).seen).toContain('sleep');
});

test('when the window gets narrow it comes back into view', () => {
	expect(think(wake(1100), { ...calm, to: 400 }, 0.1, dice()).x).toBeLessThanOrEqual(400);
});
