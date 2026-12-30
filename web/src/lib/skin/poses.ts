// How a player moves in the preview: each part turns about its joint.
import type { Box, Face, Part } from './skin.ts';

export const MOTIONS = [
	['stand', 'Standing'],
	['walk', 'Walking'],
	['run', 'Running'],
	['wave', 'Waving'],
	['jump', 'Jumping'],
	['dance', 'Dancing'],
	['sit', 'Sitting']
] as const;
export type Motion = (typeof MOTIONS)[number][0];

type Vector = Face['from'];
/** Radians forwards or backwards (negative is forwards), and out to a side. */
type Turn = [swing: number, side: number];
type Pose = Partial<Record<Part, Turn>> & { lift?: number };

/** `t` is in seconds. An arm goes out with a negative side on the right and a positive one on the left. */
function pose(motion: Motion, t: number): Pose {
	const step = (speed: number, arms: number, legs: number): Pose => {
		const s = Math.sin(t * speed);
		return {
			'right arm': [arms * s, 0],
			'left arm': [-arms * s, 0],
			'right leg': [-legs * s, 0],
			'left leg': [legs * s, 0]
		};
	};
	switch (motion) {
		case 'walk':
			return step(5, 0.6, 0.7);
		case 'run':
			return { ...step(9, 1.3, 1.1), lift: Math.abs(Math.cos(t * 9)) };
		case 'wave':
			return { 'right arm': [0, -2.5 - 0.35 * Math.sin(t * 9)], head: [0, 0.08] };
		case 'jump': {
			const up = Math.max(0, Math.sin(t * 4));
			return { lift: 1.5 * up, 'right arm': [0, -2.4 * up], 'left arm': [0, 2.4 * up] };
		}
		case 'dance': {
			const s = Math.sin(t * 6);
			return {
				'right arm': [0, -1.8 - 0.7 * s],
				'left arm': [0, 1.8 - 0.7 * s],
				'right leg': [0, -0.2 * Math.max(0, s)],
				'left leg': [0, 0.2 * Math.max(0, -s)],
				head: [0, 0.15 * s],
				lift: Math.abs(s)
			};
		}
		case 'sit':
			return {
				lift: -6,
				'right leg': [-1.45, -0.15],
				'left leg': [-1.45, 0.15],
				'right arm': [-0.6, 0],
				'left arm': [-0.6, 0]
			};
		default:
			return {};
	}
}

/** The faces of these parts, moved. */
export function posed(all: Box[], motion: Motion, t: number): Face[] {
	const { lift = 0, ...turns } = pose(motion, t);
	return all.flatMap(({ part, faces }) => {
		const [swing, side] = turns[part] ?? [0, 0];
		if (!swing && !side && !lift) return faces;
		// Neck, shoulder or hip: at the top of what hangs, at the bottom of the head.
		const [x = 0, y = 0] = {
			head: [0, 8],
			body: [0, 8],
			'right arm': [-5, 6],
			'left arm': [5, 6],
			'right leg': [-2, -4],
			'left leg': [2, -4]
		}[part];
		const [s, c, t2, c2] = [Math.sin(swing), Math.cos(swing), Math.sin(side), Math.cos(side)];
		const turn = ([px, py, pz]: Vector): Vector => {
			const [u, v] = [py * c - pz * s, py * s + pz * c];
			return [px * c2 - u * t2, px * t2 + u * c2, v];
		};
		return faces.map((face) => {
			const [fx, fy, fz] = turn([face.from[0] - x, face.from[1] - y, face.from[2]]);
			return {
				...face,
				from: [fx + x, fy + y + lift, fz] as Vector,
				across: turn(face.across),
				down: turn(face.down)
			};
		});
	});
}
