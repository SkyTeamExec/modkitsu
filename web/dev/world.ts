// Writes src/lib/globe/world.json: the outlines of the land and a point in every country, from Natural Earth,
// which is in the public domain. `bun dev/world.ts`, only when that data or the list of countries changes.
import { COUNTRIES } from '../src/lib/payouts.ts';

type Ring = [number, number][];
type Feature = {
	properties: { ISO_A2_EH: string; LABEL_X: number; LABEL_Y: number };
	geometry: { type: 'Polygon'; coordinates: Ring[] } | { type: 'MultiPolygon'; coordinates: Ring[][] };
};
const read = async (scale: number): Promise<Feature[]> => {
	const from = 'https://raw.githubusercontent.com/nvkelso/natural-earth-vector/v5.1.2/geojson';
	const answer = await fetch(`${from}/ne_${scale}m_admin_0_countries.geojson`);
	if (!answer.ok) throw new Error(`Natural Earth: ${answer.status}`);
	return (await answer.json()).features;
};
const [coarse, fine] = await Promise.all([read(110), read(50)]);
const tenth = (n: number) => Math.round(n * 10) / 10;

/** Parts that Natural Earth counts to another country, and those it has no point for. */
const points: Record<string, [lon: number, lat: number]> = {
	...{ BQ: [-68.3, 12.2], CC: [96.8, -12.2], CX: [105.6, -10.5], GF: [-53.1, 3.9], GI: [-5.4, 36.1] },
	...{ GP: [-61.6, 16.3], MQ: [-61, 14.6], RE: [55.5, -21.1], SJ: [16, 78.6], TK: [-171.8, -9.2] },
	...{ YT: [45.2, -12.8], BV: [3.4, -54.4], UM: [166.6, 19.3] }
};
for (const { properties: p } of fine)
	if (/^[A-Z]{2}$/.test(p.ISO_A2_EH)) points[p.ISO_A2_EH] ??= [tenth(p.LABEL_X), tenth(p.LABEL_Y)];
const missing = COUNTRIES.filter((c) => !points[c.value]);
if (missing.length) throw new Error(`No point for ${missing.map((c) => c.value).join(' ')}`);

const land = coarse.flatMap(({ geometry: g }) =>
	(g.type === 'Polygon' ? [g.coordinates] : g.coordinates).map(([outer]) => outer!.flat().map(tenth))
);
const file = new URL('../src/lib/globe/world.json', import.meta.url);
await Bun.write(file, JSON.stringify({ land, points }));
console.log(`${land.length} pieces of land, ${Object.keys(points).length} countries`);
