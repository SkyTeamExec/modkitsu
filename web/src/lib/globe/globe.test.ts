import { expect, test } from 'bun:test';
import { COUNTRIES } from '../payouts.ts';
import { arc, blocks, middle, placesOf, seen, shownLinks, turned } from './globe.ts';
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

test('blocks stand where there is land, and nowhere else', () => {
	const all = blocks(world.land);
	const at = (lon: number, lat: number) => {
		const see = turned({ lon, lat });
		return all.find((b) => see(b.at)[2] > Math.cos((1.6 * Math.PI) / 180))?.kind;
	};
	expect(at(113, -1)).toBe('grass'); // Borneo
	expect(at(10, 23)).toBe('sand'); // the Sahara
	expect(at(0, -85)).toBe('snow');
	expect(at(-150, 0)).toBeUndefined(); // the Pacific
	expect(at(51, 42)).toBeUndefined(); // the Caspian Sea
	expect(all.length).toBeWithin(4000, 5500);
});

test('islands are there to be recognised', () => {
	const degrees = blocks(world.land).map((b) => {
		const [x, y, z] = b.at;
		return [(Math.atan2(y, x) * 180) / Math.PI, (Math.asin(z) * 180) / Math.PI] as const;
	});
	const within = (west: number, east: number, south: number, north: number) =>
		degrees.filter(([lon, lat]) => lon > west && lon < east && lat > south && lat < north).length;
	expect(within(105, 115, -9, -5.5)).toBeGreaterThan(3); // Java
	expect(within(95, 141, -11, 6)).toBeGreaterThan(70); // Indonesia
});

test('turning many places is the same as looking at each', () => {
	const view = { lon: 40, lat: -25 };
	const [block] = blocks([[-5, -5, 5, -5, 5, 5, -5, 5]], 5);
	const lonLat = [block!.at].map(([x, y, z]) =>
		[Math.atan2(y, x), Math.asin(z)].map((r) => (r * 180) / Math.PI)
	);
	close(turned(view)(block!.at), seen(lonLat[0] as unknown as readonly [number, number], view));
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

test('too many connections are drawn for one place at a time', () => {
	const few = [{ from: 'ID', to: 'SG' }];
	expect(shownLinks(few, null)).toEqual(few);
	const many = Array.from({ length: 20 }, (_, i) => ({ from: 'ID', to: `X${i}` }));
	many.push({ from: 'DE', to: 'US' });
	expect(shownLinks(many, null)).toEqual([]);
	expect(shownLinks(many, 'DE')).toEqual([{ from: 'DE', to: 'US' }]);
});

test('each country is one mark, good while every relay there works', () => {
	const relays = [
		{ country: 'ID', online: true },
		{ country: 'ID', online: false },
		{ country: 'DE', online: true },
		{ country: '', online: true }
	];
	expect(placesOf(relays)).toEqual([
		{ country: 'ID', good: false, label: 'Indonesia, 2 relays, not working' },
		{ country: 'DE', good: true, label: 'Germany, working' }
	]);
});
