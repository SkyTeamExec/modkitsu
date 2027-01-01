import { expect, test } from 'bun:test';
import { SEASONS } from './season.ts';
import { heroWorld, Renderer } from './voxel.js';
import { LOOKS } from './voxel.seasons.js';

const blocks = (seed: number, season = 'none') => {
	const { map } = heroWorld(seed, season) as never as { map: Map<string, { c: number[] }> };
	return JSON.stringify([...map].map(([key, block]) => [key, block.c]));
};

test('a seed always builds the same island, and another seed another one', () => {
	expect(heroWorld(7).lamps.length).toBeGreaterThan(0);
	expect(blocks(7)).toBe(blocks(7));
	expect(blocks(7)).not.toBe(blocks(8));
});

test('every season has an island of its own', () => {
	expect(Object.keys(LOOKS).sort()).toEqual(Object.keys(SEASONS).sort());
	const all = ['none', ...Object.keys(SEASONS)].map((season) => blocks(7, season));
	expect(new Set(all).size).toBe(all.length);
	// A colour a season forgot to name would leave a block without one.
	expect(all.join()).not.toContain('null');
});

// The island is decoration: a lost context must leave it out, not take the page with it.
test('a lost graphics context draws nothing and does not throw', () => {
	const gl = new Proxy({ isContextLost: () => true } as Record<string, unknown>, {
		get: (own, name: string) => own[name] ?? (() => null)
	});
	const renderer = new Renderer({ getContext: () => gl } as unknown as HTMLCanvasElement);
	expect(renderer.gl).toBeNull();
});
