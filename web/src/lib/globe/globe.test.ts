import { expect, test } from 'bun:test';
import { COUNTRIES } from '../payouts.ts';
import { arc, land, middle, seen } from './globe.ts';
import world from './world.json';

const close = (got: readonly number[], want: number[]) =>
	want.forEach((n, i) => expect(got[i]).toBeCloseTo(n, 6));

test('places are where one looks for them', () => {
	const view = { lon: 100, lat: 0 };
	close(seen([100, 0], view), [0, 0, 1]);
	close(seen([190, 0], view), [1, 0, 0]); // east is right
	close(seen([100, 90], view), [0, -1, 0]); // north is up
	close(seen([-80, 0], view), [0, 0, -1]);
	close(seen([10, 50], { lon: 10, lat: 50 }), [0, 0, 1]);
});

test('land on the far side is not drawn, and nothing leaves the globe', () => {
	const square = [[-5, -5, 5, -5, 5, 5, -5, 5]];
	expect(land(square, { lon: 180, lat: 0 })).toBe('');
	const path = land(world.land, { lon: 110, lat: 10 });
	const numbers = path.match(/-?[\d.]+ -?[\d.]+/g)!.map((p) => p.split(' ').map(Number));
	expect(Math.max(...numbers.map(([x, y]) => Math.hypot(x!, y!)))).toBeLessThan(100.2);
});

test('an arc goes over the edge and ends behind it', () => {
	const view = { lon: 0, lat: 0 };
	expect(arc([-20, 0], [20, 0], view)).toStartWith('M-34.2 0.0');
	expect(arc([170, 0], [190, 0], view)).toBe('');
	expect(arc([5, 5], [5, 5], view)).toBe('');
});

test('the globe turns to what there is', () => {
	const { lon, lat } = middle([
		[100, 0],
		[120, 0]
	]);
	close([lon, lat], [110, 0]);
	expect(middle([])).toEqual({ lon: 110, lat: 10 });
});

test('every country that can be chosen is on the map', () => {
	const points: Record<string, number[]> = world.points;
	expect(COUNTRIES.filter((c) => !points[c.value])).toEqual([]);
	expect(points.SG).toEqual([103.8, 1.4]);
});
