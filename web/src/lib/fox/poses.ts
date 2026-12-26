// The joints of FoxBody.svelte and how it holds them. Still pictures and the walking fox share these.

/** Where each part turns, in the drawing's units. */
export const JOINTS = {
	whole: [64, 96],
	tail: [38, 54],
	hindFar: [53, 60],
	foreFar: [85, 62],
	trunk: [44, 66],
	hindNear: [45, 60],
	foreNear: [78, 62],
	scarf: [80, 50],
	head: [84, 44]
} as const;
export type Joint = keyof typeof JOINTS;
/** Turn in degrees, shift, and how tall it still is. */
export type Bend = { r: number; x: number; y: number; s: number };

export const bend = (joint: Joint, { r, x, y, s }: Bend) => {
	const [ox, oy] = JOINTS[joint];
	const n = (v: number) => Math.round(v * 100) / 100;
	return `translate(${n(ox + x)} ${n(oy + y)}) rotate(${n(r)}) scale(1 ${n(s)}) translate(${-ox} ${-oy})`;
};

const REST: Bend = { r: 0, x: 0, y: 0, s: 1 };
type Held = Partial<Record<Joint, Partial<Bend>>>;
const sit: Held = {
	trunk: { r: -36, y: 17 },
	hindNear: { x: 2, y: 17, s: 0.53 },
	hindFar: { x: 2, y: 17, s: 0.53 },
	foreNear: { x: -4 },
	foreFar: { x: -5 },
	head: { x: -14, y: -9 },
	scarf: { x: -14, y: -7 },
	tail: { r: -62, x: -4, y: 25 }
};
const poses = {
	stand: {},
	sit,
	/** Sitting, with its nose in the air. */
	up: { ...sit, head: { x: -14, y: -9, r: -16 } },
	/** Sitting, with its head to one side. */
	tilt: { ...sit, head: { x: -13, y: -7, r: 13 } },
	low: {
		head: { y: 9, r: 6 },
		trunk: { y: 7 },
		scarf: { y: 8 },
		tail: { r: -34, y: 7 },
		hindNear: { y: 7, s: 0.8 },
		hindFar: { y: 7, s: 0.8 },
		foreNear: { y: 7, s: 0.8 },
		foreFar: { y: 7, s: 0.8 }
	},
	sniff: {
		head: { x: 4, y: 30, r: 24 },
		trunk: { r: 9 },
		scarf: { x: 2, y: 9, r: -14 },
		foreNear: { y: 7, s: 0.8 },
		foreFar: { y: 7, s: 0.8 },
		tail: { r: 14, y: -2 }
	},
	stretch: {
		trunk: { r: 17, y: 3 },
		head: { x: -2, y: 25, r: -14 },
		scarf: { x: 0, y: 17 },
		foreNear: { r: -62, x: 6, y: 15, s: 0.86 },
		foreFar: { r: -58, x: 6, y: 15, s: 0.86 },
		tail: { r: 38, y: -6 }
	},
	sleep: {
		...{ trunk: { y: 25 }, hindNear: { x: 2, y: 25, s: 0.31 }, hindFar: { y: 26, s: 0.28 } },
		...{ foreNear: { y: 27, s: 0.2 }, foreFar: { y: 27, s: 0.2 }, scarf: { y: 26, r: -24 } },
		...{ head: { x: -5, y: 43, r: 7 }, tail: { r: -72, x: 1, y: 29 } }
	},
	leap: {
		whole: { r: -9 },
		foreNear: { r: -52 },
		foreFar: { r: -40 },
		hindNear: { r: 46 },
		hindFar: { r: 34 },
		tail: { r: -44 },
		head: { r: -4 },
		scarf: { r: 40 }
	}
} satisfies Record<string, Held>;
export type Pose = keyof typeof poses;

export function held(pose: Pose, joint: Joint): Bend {
	return { ...REST, ...(poses[pose] as Held)[joint] };
}
