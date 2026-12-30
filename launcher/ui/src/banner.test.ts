import { expect, test } from 'bun:test';
import { HEIGHT, KIND_NAMES, scene, WIDTH } from './banner.ts';

test('a word always gives the same picture, another word another', () => {
	expect(scene('a')).toEqual(scene('a'));
	expect(scene('a')).not.toEqual(scene('b'));
});

test('every kind comes up, and nothing is drawn with a size that is not one', () => {
	const seen = new Set<string>();
	for (let i = 0; i < 400; i++) {
		const made = scene(`instance ${i}`);
		seen.add(made.kind);
		for (const [x, y, w, h] of made.blocks) {
			expect(w).toBeGreaterThan(0);
			expect(h).toBeGreaterThan(0);
			expect(x).toBeLessThanOrEqual(WIDTH);
			expect(y).toBeLessThanOrEqual(HEIGHT);
		}
	}
	expect(seen.size).toBe(KIND_NAMES.length);
});
