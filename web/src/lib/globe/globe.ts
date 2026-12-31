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

/** The outlines of land as an SVG path. What reaches over the edge is laid along it. */
export function land(rings: number[][], view: View): string {
	let path = '';
	for (const ring of rings) {
		let part = '';
		let front = false;
		for (let i = 0; i < ring.length; i += 2) {
			const [x, y, z] = seen([ring[i]!, ring[i + 1]!], view);
			front ||= z > 0;
			const edge = z > 0 ? 1 : Math.hypot(x, y) || 1;
			part += `${i ? 'L' : 'M'}${at(x / edge, y / edge)}`;
		}
		if (front) path += `${part}Z`;
	}
	return path;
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

/** Every 30 degrees. */
export function grid(view: View): string {
	const steps = (from: number, to: number) =>
		Array.from({ length: (to - from) / 5 + 1 }, (_, i) => from + i * 5);
	const meridians = steps(-180, 175).filter((lon) => lon % 30 === 0);
	return [
		...meridians.map((lon) => line(steps(-90, 90).map((lat) => seen([lon, lat], view)))),
		...[-60, -30, 0, 30, 60].map((lat) => line(steps(-180, 180).map((lon) => seen([lon, lat], view))))
	].join('');
}

const vector = ([lon, lat]: Point) =>
	[
		Math.cos(lat * RAD) * Math.cos(lon * RAD),
		Math.cos(lat * RAD) * Math.sin(lon * RAD),
		Math.sin(lat * RAD)
	] as const;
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
	return { lon, lat: Math.max(-50, Math.min(50, lat)) };
}
