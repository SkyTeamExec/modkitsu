// Moves the parts of a player: each turns about its joint, and arms and legs also bend in the middle.
import type { Box, Face, Part } from './skin.ts';

type Vector = Face['from'];
/**
 * Radians. `swing` is about the shoulders' line (negative is forwards, for the head up), `turn` about
 * the way up and `side` to the side (positive is its left). `bend` is of the elbow or knee.
 */
export type Joint = [swing: number, turn: number, side: number, bend: number];
export type Pose = Record<Part, Joint> & {
	/** In pixels of the skin: how far the hips are to the side, how low, and how high above the ground. */
	whole: [sway: number, crouch: number, lift: number];
	/** How far the cape is blown away from the back, in radians. */
	cape: number;
};

export const still = (): Pose => ({
	head: [0, 0, 0, 0],
	body: [0, 0, 0, 0],
	'right arm': [0, 0, 0, 0],
	'left arm': [0, 0, 0, 0],
	'right leg': [0, 0, 0, 0],
	'left leg': [0, 0, 0, 0],
	whole: [0, 0, 0],
	cape: 0
});

/** Neck, shoulder or hip: at the top of what hangs, at the bottom of the head. */
const JOINTS: Record<Part, Vector> = {
	head: [0, 8, 0],
	body: [0, -4, 0],
	'right arm': [-5, 6, 0],
	'left arm': [5, 6, 0],
	'right leg': [-2, -4, 0],
	'left leg': [2, -4, 0]
};
const LEG = 12;

const add = (a: Vector, b: Vector): Vector => [a[0] + b[0], a[1] + b[1], a[2] + b[2]];
const minus = (a: Vector, b: Vector): Vector => [a[0] - b[0], a[1] - b[1], a[2] - b[2]];
/** Turns points about one: first the swing, then the turn, then the side. */
function about(at: Vector, [swing, turn, side]: Joint) {
	const [a, b, c, d, e, f] = [swing, turn, side].flatMap((n) => [Math.sin(n), Math.cos(n)]) as [
		...[number, number, number, number, number, number]
	];
	return (p: Vector): Vector => {
		const [x, y, z] = minus(p, at);
		const [y1, z1] = [y * b - z * a, y * a + z * b];
		const [x2, z2] = [x * d + z1 * c, z1 * d - x * c];
		return add(at, [x2 * f - y1 * e, x2 * e + y1 * f, z2]);
	};
}
/** A face between four corners. */
const between = (face: Face, tl: Vector, tr: Vector, bl: Vector, br: Vector): Face => ({
	...{ ...face, from: tl, across: minus(tr, tl), down: minus(bl, tl) },
	skew: minus(minus(br, tr), minus(bl, tl))
});

/** An arm or leg bent in the middle. Both halves end where they meet, so that no gap opens. */
function bent({ faces }: Box, angle: number): Face[] {
	const ys = faces.flatMap((f) => [f.from[1], f.from[1] + f.down[1]]);
	const middle = (Math.max(...ys) + Math.min(...ys)) / 2;
	const slope = Math.tan(angle / 2);
	const lower = about([0, middle, 0], [angle, 0, 0, 0]);
	return faces.flatMap((face) => {
		const { from: tl, across, down, side, v, h } = face;
		const [tr, bl] = [add(tl, across), add(tl, down)];
		const br = add(tr, down);
		if (side === 'top') return face;
		if (side === 'bottom') return between(face, lower(tl), lower(tr), lower(bl), lower(br));
		const ring = ([x, , z]: Vector, way: number): Vector => [x, middle + way * z * slope, z];
		return [
			between({ ...face, h: h / 2 }, tl, tr, ring(tl, -1), ring(tr, -1)),
			between(
				{ ...face, v: v + h / 2, h: h / 2 },
				lower(ring(tl, 1)),
				lower(ring(tr, 1)),
				lower(bl),
				lower(br)
			)
		];
	});
}

/** The faces of these parts, and of a cape, as they are in this pose. */
export function posed(all: Box[], pose: Pose, cape: Face[] = []): Face[] {
	const [sway, crouch, lift] = pose.whole;
	const chest = about(JOINTS.body, pose.body);
	const move = (p: Vector) => add(p, [sway, lift - crouch, 0]);
	// The feet stay where they are while the hips go down or to the side.
	const knee = 2 * Math.acos(Math.max(0.5, 1 - crouch / LEG));
	const lean = -Math.atan(sway / LEG) * Math.max(0, 1 - lift);
	const placed = (faces: Face[], to: (p: Vector) => Vector) =>
		faces.map((face) => {
			const { from, across, down, skew = [0, 0, 0] } = face;
			const [tl, tr, bl] = [to(from), to(add(from, across)), to(add(from, down))];
			return between(face, tl, tr, bl, to(add(add(add(from, across), down), skew)));
		});
	return [
		...all.flatMap((box) => {
			const { part } = box;
			const [swing, turn, side, bend] = pose[part];
			if (part === 'body') return placed(box.faces, (p) => move(chest(p)));
			const leg = part.endsWith('leg');
			const joint = about(JOINTS[part], leg ? [swing - knee / 2, turn, side + lean, 0] : pose[part]);
			const angle = part === 'head' ? 0 : leg ? bend + knee : -bend;
			const faces = Math.abs(angle) < 1e-3 ? box.faces : bent(box, angle);
			return placed(faces, (p) => move(leg ? joint(p) : chest(joint(p))));
		}),
		...placed(cape, (p) => move(chest(about([0, 8, -2.3], [pose.cape, 0, 0, 0])(p))))
	];
}
