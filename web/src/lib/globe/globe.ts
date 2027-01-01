// A globe seen from far away: what lies where on a circle of radius 1, with north up.
export type Point = readonly [lon: number, lat: number]; // in degrees
export type View = { lon: number; lat: number }; // what is in the middle

const RAD = Math.PI / 180;

/** Right, down and towards the eye. With z below 0 it is on the far side. */
export function seen([lon, lat]: Point, view: View, height = 1): [x: number, y: number, z: number] {
	const [l, p, p0] = [(lon - view.lon) * RAD, lat * RAD, view.lat * RAD];
	const x = Math.cos(p) * Math.sin(l);
	const y = Math.cos(p0) * Math.sin(p) - Math.sin(p0) * Math.cos(p) * Math.cos(l);
	const z = Math.sin(p0) * Math.sin(p) + Math.cos(p0) * Math.cos(p) * Math.cos(l);
	return [x * height, -y * height, z * height];
}

const at = (x: number, y: number) => `${(x * 100).toFixed(1)} ${(y * 100).toFixed(1)}`;

/** Whether a point lies in a ring of [lon, lat, lon, lat, ...]. */
function within(ring: number[], lon: number, lat: number): boolean {
	let odd = false;
	for (let i = 0, j = ring.length - 2; i < ring.length; j = i, i += 2) {
		const [x, y, u, v] = [ring[i]!, ring[i + 1]!, ring[j]!, ring[j + 1]!];
		if (y > lat !== v > lat && lon < ((u - x) * (lat - y)) / (v - y) + x) odd = !odd;
	}
	return odd;
}

type Vector = readonly [x: number, y: number, z: number];
/** A block of land: its middle and its four corners, as places in space, and what grows on it. */
export type Block = { at: Vector; corners: readonly Vector[]; kind: 'grass' | 'sand' | 'snow' };

/** The dry parts of the world, roughly: [west, east, south, north]. */
const DRY = [
	[-17, 35, 15, 31],
	[35, 60, 14, 32],
	[52, 75, 36, 45],
	[80, 110, 38, 44],
	[118, 142, -30, -20],
	[14, 24, -28, -18]
] as const;

/** The land as blocks of the same size everywhere, `size` degrees wide. */
export function blocks(rings: number[][], size = 1.5): Block[] {
	const boxes = rings.map((ring) => {
		const [lons, lats] = [ring.filter((_, i) => i % 2 === 0), ring.filter((_, i) => i % 2)];
		return [Math.min(...lons), Math.max(...lons), Math.min(...lats), Math.max(...lats)] as const;
	});
	const made: Block[] = [];
	for (let lat = -90 + size / 2; lat < 90; lat += size) {
		const count = Math.max(1, Math.round((360 * Math.cos(lat * RAD)) / size));
		for (let i = 0; i < count; i++) {
			const [wide, lon] = [360 / count, -180 + ((i + 0.5) * 360) / count];
			let odd = false;
			rings.forEach((ring, n) => {
				const [west, east, south, north] = boxes[n]!;
				if (lon >= west && lon <= east && lat >= south && lat <= north && within(ring, lon, lat)) odd = !odd;
			});
			if (!odd) continue;
			const dry = DRY.some(([w, e, s, n]) => lon > w && lon < e && lat > s && lat < n);
			const cold = lat > 68 || lat < -60 || (lat > 61 && lon < -20 && lon > -55);
			made.push({
				at: vector([lon, lat]),
				// A little apart, so that each is seen as a block.
				corners: [
					[-0.46, -0.46],
					[0.46, -0.46],
					[0.46, 0.46],
					[-0.46, 0.46]
				].map(([x, y]) => vector([lon + x! * wide, lat + y! * size])),
				kind: cold ? 'snow' : dry ? 'sand' : 'grass'
			});
		}
	}
	return made;
}

/** Turns places in space the way `seen` does, for many of them at once. */
export function turned(view: View): (v: Vector) => [x: number, y: number, z: number] {
	const [cl, sl] = [Math.cos(view.lon * RAD), Math.sin(view.lon * RAD)];
	const [cp, sp] = [Math.cos(view.lat * RAD), Math.sin(view.lat * RAD)];
	return ([x, y, z]) => {
		const front = x * cl + y * sl;
		return [y * cl - x * sl, sp * front - cp * z, cp * front + sp * z];
	};
}

/** A line of points, only where the globe does not hide it. */
function line(points: [x: number, y: number, z: number][]): string {
	let path = '';
	let drawing = false;
	for (const [x, y, z] of points) {
		const shown = z > 0 || Math.hypot(x, y) > 1;
		if (shown) path += `${drawing ? 'L' : 'M'}${at(x, y)}`;
		drawing = shown;
	}
	return path;
}

function vector([lon, lat]: Point): Vector {
	const flat = Math.cos(lat * RAD);
	return [flat * Math.cos(lon * RAD), flat * Math.sin(lon * RAD), Math.sin(lat * RAD)];
}
const point = ([x, y, z]: readonly [number, number, number]): Point => [
	Math.atan2(y, x) / RAD,
	Math.atan2(z, Math.hypot(x, y)) / RAD
];

/** The shortest way between two places, as an arc above the ground: the longer, the higher. */
export function arc(a: Point, b: Point, view: View): string {
	const [u, v] = [vector(a), vector(b)];
	const angle = Math.acos(Math.min(1, Math.max(-1, u[0] * v[0] + u[1] * v[1] + u[2] * v[2])));
	if (angle < 1e-6 || angle > Math.PI - 1e-6) return '';
	const steps = 32;
	return line(
		Array.from({ length: steps + 1 }, (_, i) => {
			const t = i / steps;
			const [p, q] = [Math.sin((1 - t) * angle) / Math.sin(angle), Math.sin(t * angle) / Math.sin(angle)];
			const between = [p * u[0] + q * v[0], p * u[1] + q * v[1], p * u[2] + q * v[2]] as const;
			return seen(point(between), view, 1 + 0.12 * angle * Math.sin(Math.PI * t));
		})
	);
}

/** Where to look from to have these places in front. */
export function middle(points: Point[]): View {
	const sum = points.map(vector).reduce(([a, b, c], [x, y, z]) => [a + x, b + y, c + z] as const, [0, 0, 0]);
	if (Math.hypot(...sum) < 0.01) return { lon: 110, lat: 10 };
	const [lon, lat] = point(sum as readonly [number, number, number]);
	return { lon, lat: Math.max(-25, Math.min(25, lat)) };
}

/** All connections while they can be told apart, else only those of the place that was chosen. */
export function shownLinks<L extends { from: string; to: string }>(links: L[], chosen: string | null): L[] {
	if (links.length <= 12) return links;
	return links.filter((l) => l.from === chosen || l.to === chosen);
}

const regions = new Intl.DisplayNames('en', { type: 'region' });
export const placeName = (country: string) => (country ? regions.of(country)! : 'Place unknown');

/** One mark for each country where relays are known to be. */
export function placesOf(relays: { country: string; online: boolean }[]) {
	return [...Map.groupBy(relays, (r) => r.country)]
		.filter(([country]) => country)
		.map(([country, there]) => {
			const good = there.every((r) => r.online);
			const many = there.length > 1 ? `, ${there.length} relays` : '';
			return { country, good, label: `${placeName(country)}${many}, ${good ? 'working' : 'not working'}` };
		});
}
