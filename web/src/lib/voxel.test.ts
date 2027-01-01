import { expect, test } from 'bun:test';
import { heroWorld } from './voxel.js';

test('a seed always builds the same island, and another seed another one', () => {
	const blocks = (seed: number) => JSON.stringify(heroWorld(seed));
	expect(heroWorld(7).lamps.length).toBeGreaterThan(0);
	expect(blocks(7)).toBe(blocks(7));
	expect(heroWorld(8).water).toBeDefined();
	expect([...(heroWorld(7) as never as { map: Map<string, unknown> }).map.keys()].join()).not.toBe(
		[...(heroWorld(8) as never as { map: Map<string, unknown> }).map.keys()].join()
	);
});
