// Runs in the browser that dev/mascot.ts opens: gives a model bones and draws its poses.
import * as THREE from 'three';
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js';
import { SHAPE, type Clip, type Still } from '../src/lib/fox/clips.ts';

type V = [number, number, number];
/** Turns in degrees around x, y and z. For arms and legs of the left side; the right one mirrors. */
type Pose = {
	/** Of everything: which way it looks, and how high it is off the ground. */
	yaw?: number;
	up?: number;
	lean?: V;
	trunk?: V;
	head?: V;
	arm?: { left: V; right: V };
	elbow?: { left: number; right: number };
	leg?: { left: V; right: V };
	knee?: { left: number; right: number };
	/** Up and to the side. The end follows later. */
	tail?: [number, number];
	/** For the end of the tail. */
	late?: [number, number];
};
const wave = (t: number, shift = 0) => Math.sin((t + shift) * Math.PI * 2);
const both = <T>(left: T, right = left) => ({ left, right });
/** The arms are held out in the models; so much lower they hang. */
const HANG = 30;
const rest = (t: number): Pose => ({
	yaw: 26,
	trunk: [wave(t) * 0.8, 0, 0],
	head: [wave(t, -0.1) * 1.2, 0, 0],
	arm: both([0, 0, HANG + wave(t) * 1.5] as V),
	elbow: both(14),
	tail: [wave(t) * 4, wave(t, 0.1) * 13],
	late: [wave(t, -0.15) * 5, wave(t, -0.12) * 18]
});
const steps = (t: number, swing: number, bend: number): Pose => {
	const leg = (s: number): V => [-wave(t, s) * swing, 0, 0];
	// The knee gives while the leg comes forward.
	const knee = (s: number) => 6 + Math.max(0, wave(t, s + 0.25)) * bend;
	return { leg: both(leg(0), leg(0.5)), knee: both(knee(0), knee(0.5)) };
};
/** What it can do: the pose at each part of the round, from 0 to 1. */
export const CLIPS: Record<Clip, { pose: (t: number) => Pose }> = {
	idle: { pose: rest },
	walk: {
		pose: (t) => ({
			...steps(t, 24, 34),
			yaw: 62,
			lean: [2, 0, 0],
			trunk: [1, wave(t) * 5, 0],
			head: [0, -wave(t) * 4, wave(t) * 1.5],
			arm: both([wave(t) * 26, 0, HANG + 4], [-wave(t) * 26, 0, HANG + 4]),
			elbow: both(22),
			tail: [wave(t * 2) * 4, wave(t) * 12],
			late: [wave(t * 2, -0.15) * 5, wave(t, -0.15) * 14]
		})
	},
	run: {
		pose: (t) => ({
			...steps(t, 48, 78),
			yaw: 66,
			up: Math.abs(wave(t)) * 0.035,
			lean: [12, 0, 0],
			trunk: [2, wave(t) * 9, 0],
			head: [-9 + wave(t * 2) * 1.5, -wave(t) * 7, 0],
			arm: both([wave(t) * 50, 0, HANG], [-wave(t) * 50, 0, HANG]),
			elbow: both(72),
			tail: [16 + wave(t * 2) * 8, wave(t) * 8],
			late: [wave(t * 2, -0.2) * 14, wave(t, -0.2) * 10]
		})
	},
	look: {
		pose: (t) => ({
			...rest(t),
			lean: [5, 0, 0],
			trunk: [6, wave(t) * 7, 0],
			head: [3, wave(t) * 20, wave(t) * 9],
			arm: both([14, 0, HANG - 4]),
			elbow: both(30)
		})
	},
	watch: {
		pose: (t) => ({
			...rest(t),
			trunk: [-3, 0, 0],
			head: [-13 + wave(t) * 2, 6, 6 + wave(t) * 3],
			arm: both([12, 0, HANG], [-34, 0, HANG]),
			elbow: both(14, 62)
		})
	},
	wave: {
		pose: (t) => ({
			...rest(t),
			trunk: [0, 0, 3 + wave(t) * 2],
			head: [0, 0, 8 + wave(t) * 3],
			arm: both([0, 0, HANG], [-10, 0, -58 + wave(t * 2) * 13]),
			elbow: both(14, 18),
			tail: [6, wave(t * 2) * 18],
			late: [4, wave(t * 2, -0.15) * 20]
		})
	},
	jump: {
		pose: (t) => ({
			...rest(t),
			trunk: [-4, 0, wave(t) * 3],
			head: [-6, 0, wave(t) * 6],
			arm: both([-8, 0, -56 + wave(t * 2) * 9]),
			elbow: both(12),
			leg: both([-14, 0, 6], [10, 0, 6]),
			knee: both(34, 40),
			tail: [18 + wave(t * 2) * 6, wave(t) * 14],
			late: [10, wave(t, -0.15) * 16]
		})
	},
	nap: {
		pose: (t) => ({
			...rest(t),
			yaw: 34,
			lean: [6, 0, 0],
			trunk: [9 + wave(t) * 1.6, 0, 0],
			head: [27 + wave(t, -0.08) * 3, 0, 9],
			arm: both([8, 0, HANG + 5]),
			elbow: both(6),
			leg: both([-13, 0, 0]),
			knee: both(22),
			tail: [-9 + wave(t) * 2, 4],
			late: [-6 + wave(t, -0.1) * 3, 6]
		})
	},
	// From facing one side to facing the other, past the one who looks. Shown once, first to last picture.
	turn: {
		pose: (t) => {
			const done = Math.min(1, (t * 8) / 7);
			return {
				...rest(0),
				...steps(done / 2, 10, 24),
				yaw: 56 - 112 * done,
				up: Math.sin(done * Math.PI) * 0.025,
				arm: both([0, 0, HANG - 12 * Math.sin(done * Math.PI)]),
				tail: [8, 18 * Math.sin(done * Math.PI * 2)]
			};
		}
	},
	// Lifted by the scruff: arms out, legs and tail hang and swing.
	held: {
		pose: (t) => ({
			yaw: 18,
			trunk: [3, 0, wave(t) * 2],
			head: [6, 0, -wave(t, 0.1) * 5],
			arm: both([-10, 0, -14 + wave(t * 2) * 7]),
			elbow: both(24),
			leg: both([-10 + wave(t) * 9, 0, 3], [-10 - wave(t) * 9, 0, 3]),
			knee: both(26 + wave(t, 0.25) * 10, 26 - wave(t, 0.25) * 10),
			tail: [-18, wave(t) * 10],
			late: [-10, wave(t, -0.15) * 14]
		})
	},
	spin: {
		pose: (t) => ({
			...rest(t),
			yaw: 26 + t * 360,
			arm: both([0, 0, 6]),
			elbow: both(10),
			tail: [10, -20],
			late: [6, -24]
		})
	},
	stretch: {
		pose: (t) => {
			const far = 0.5 - Math.cos(t * Math.PI * 2) / 2;
			return {
				...rest(t),
				trunk: [-7 * far, 0, 4 * far],
				head: [-9 * far, 0, 6 * far],
				arm: both([-6 * far, 0, HANG - 92 * far]),
				elbow: both(14 + 20 * far),
				tail: [16 * far, 8 * far],
				late: [14 * far, 8 * far]
			};
		}
	}
};
/** Single pictures, larger. */
export const STILLS: Record<Still, Pose> = {
	hello: { ...CLIPS.wave.pose(0.12), yaw: 14 },
	lost: { ...CLIPS.watch.pose(0.3), yaw: 30 },
	empty: { ...CLIPS.look.pose(0.2), yaw: 34, head: [14, 10, 10] },
	carry: {
		...rest(0.2),
		yaw: 34,
		lean: [-4, 0, 0],
		arm: both([-52, 0, HANG + 4]),
		elbow: both(26),
		leg: both([-12, 0, 0], [12, 0, 0]),
		knee: both(4, 10)
	}
};

/** Where the bones are, in heights of the model. x is to its left, z to its front. */
const HIP: V = [0.05, 0.235, 0];
const KNEE: V = [0.05, 0.13, 0];
const SHOULDER: V = [0.07, 0.462, 0];
const NECK = 0.515;
const WAIST = 0.3;
const BONES = [
	...['trunk', 'head', 'armL', 'armR', 'elbowL', 'elbowR', 'legL', 'legR', 'kneeL', 'kneeR'],
	...['tail', 'tail2', 'tail3', 'whole']
] as const;
type Bone = (typeof BONES)[number];
const ramp = (from: number, to: number, x: number) => {
	const t = Math.min(1, Math.max(0, (x - from) / (to - from)));
	return t * t * (3 - 2 * t);
};

/**
 * Which points belong to the arms. They are held apart from the body in the models, so whoever walks
 * over the surface from the hands meets the sleeves. At the shoulder the way goes on to the coat and to
 * a bag that hangs there, so nobody may turn round and walk outwards again.
 */
function arms(at: Float32Array, triangles: ArrayLike<number>) {
	const count = at.length / 3;
	const hand = [0, 0, 0];
	for (let i = 0; i < count; i++)
		if (
			Math.abs(at[i * 3]!) > 0.22 &&
			at[i * 3 + 1]! > 0.3 &&
			at[i * 3 + 1]! < 0.48 &&
			at[i * 3 + 2]! > -0.08
		) {
			hand[0]! += Math.abs(at[i * 3]!);
			hand[1]! += at[i * 3 + 1]!;
			hand[2]!++;
		}
	const way = new THREE.Vector2(hand[0]! / hand[2]! - SHOULDER[0], hand[1]! / hand[2]! - SHOULDER[1]);
	const elbow: V = [SHOULDER[0] + way.x * 0.52, SHOULDER[1] + way.y * 0.52, 0];
	way.normalize();
	// Points at one place are one, whatever their part of the texture.
	const same = new Int32Array(count).fill(-1);
	const first = new Map<number, number>();
	const out = new Float32Array(count);
	const STEPS = 400;
	const wait: number[][] = Array.from({ length: STEPS + 1 }, () => []);
	const step = (along: number) => Math.min(STEPS, Math.max(0, Math.round((along + 0.02) * 1000)));
	const nearest = new Float32Array(count).fill(-1);
	for (let i = 0; i < count; i++) {
		const [x, y, z] = [at[i * 3]!, at[i * 3 + 1]!, at[i * 3 + 2]!];
		const [u, v] = [Math.abs(x) - SHOULDER[0], y - SHOULDER[1]];
		const along = u * way.x + v * way.y;
		const off = Math.abs(v * way.x - u * way.y);
		if (along < -0.012 || off > 0.055 + 0.045 * ramp(0.04, 0.1, along) || z < -0.12) continue;
		const key = (Math.round((x + 1) * 5e4) * 1e5 + Math.round(y * 5e4)) * 1e5 + Math.round((z + 1) * 4e4);
		const seen = first.get(key);
		if (seen === undefined) first.set(key, i);
		same[i] = seen ?? i;
		out[i] = along;
		if (seen === undefined && Math.abs(x) > 0.21) {
			nearest[i] = along;
			wait[step(along)]!.push(i);
		}
	}
	const next = new Map<number, number[]>();
	for (let t = 0; t < triangles.length; t += 3)
		for (let k = 0; k < 3; k++) {
			const [a, b] = [same[triangles[t + k]!]!, same[triangles[t + ((k + 1) % 3)]!]!];
			if (a < 0 || b < 0 || a === b) continue;
			next.set(a, [...(next.get(a) ?? []), b]);
			next.set(b, [...(next.get(b) ?? []), a]);
		}
	// The way that stays furthest out is tried first.
	for (let n = STEPS; n >= 0; n--)
		for (let i = wait[n]!.pop(); i !== undefined; i = wait[n]!.pop())
			for (const j of next.get(i) ?? []) {
				if (out[j]! > nearest[i]! + 0.02) continue;
				const far = Math.min(nearest[i]!, out[j]!);
				if (far <= nearest[j]!) continue;
				nearest[j] = far;
				wait[Math.min(n, step(far))]!.push(j);
			}
	return { way, elbow, isArm: same.map((i) => (i >= 0 && nearest[i]! > -1 ? 1 : 0)) };
}

export type Shape = {
	/** Where the body ends behind and the tail begins. */
	back: number;
	/** The middle of the body from front to back. */
	middle: number;
};
export async function model(url: string, shape: Shape, paint = false) {
	const { scene } = await new GLTFLoader().loadAsync(url);
	scene.updateWorldMatrix(true, true);
	let found: THREE.Mesh | undefined;
	scene.traverse((o) => {
		if ((o as THREE.Mesh).isMesh) found = o as THREE.Mesh;
	});
	const source = found!;
	const old = source.geometry;
	const count = old.attributes.position!.count;
	// Stored in whole numbers; bones need real ones, one high and standing on the ground.
	const box = new THREE.Box3().setFromObject(source, true);
	const size = 1 / (box.max.y - box.min.y);
	const at = new Float32Array(count * 3);
	const normals = new Float32Array(count * 3);
	const p = new THREE.Vector3();
	const n = new THREE.Vector3();
	const straight = new THREE.Matrix3().getNormalMatrix(source.matrixWorld);
	const mid = (box.min.x + box.max.x) / 2;
	for (let i = 0; i < count; i++) {
		p.fromBufferAttribute(old.attributes.position!, i).applyMatrix4(source.matrixWorld);
		at.set([(p.x - mid) * size, (p.y - box.min.y) * size, p.z * size - shape.middle], i * 3);
		n.fromBufferAttribute(old.attributes.normal!, i).applyMatrix3(straight).normalize();
		normals.set([n.x, n.y, n.z], i * 3);
	}

	// Where the tail runs: the middle of what lies behind the body, near and far.
	const isTail = (y: number, z: number) =>
		ramp(shape.back, shape.back - 0.05, z) * ramp(0.47, 0.43, y) * ramp(0.08, 0.12, y);
	const parts = [new THREE.Vector3(), new THREE.Vector3(), new THREE.Vector3(), new THREE.Vector3()];
	const sums = [0, 0, 0, 0];
	let end = 0;
	for (let i = 0; i < count; i++)
		if (isTail(at[i * 3 + 1]!, at[i * 3 + 2]!) > 0.5) end = Math.min(end, at[i * 3 + 2]!);
	const long = shape.back - end;
	for (let i = 0; i < count; i++) {
		const [x, y, z] = [at[i * 3]!, at[i * 3 + 1]!, at[i * 3 + 2]!];
		if (isTail(y, z) < 0.05) continue;
		const part = Math.min(3, Math.floor(((shape.back - z) / long) * 4));
		parts[part]!.add(p.set(x, y, z));
		sums[part]!++;
	}
	parts.forEach((v, k) => v.divideScalar(sums[k] || 1));

	const rig = Object.fromEntries(
		BONES.map((name) => [name, Object.assign(new THREE.Bone(), { name })])
	) as Record<Bone, THREE.Bone>;
	const place = (name: Bone, on: Bone | null, spot: V | THREE.Vector3) => {
		const world = Array.isArray(spot) ? new THREE.Vector3(...spot) : spot.clone();
		rig[name].userData.world = world;
		rig[name].position.copy(on ? world.clone().sub(rig[on].userData.world as THREE.Vector3) : world);
		if (on) rig[on].add(rig[name]);
	};
	const right = ([x, y, z]: V): V => [-x, y, z];
	const { way, elbow, isArm } = arms(at, old.index!.array);
	place('whole', null, [0, 0, 0]);
	place('trunk', 'whole', [0, WAIST, 0]);
	place('head', 'trunk', [0, NECK, 0]);
	place('armL', 'trunk', SHOULDER);
	place('armR', 'trunk', right(SHOULDER));
	place('elbowL', 'armL', elbow);
	place('elbowR', 'armR', right(elbow));
	place('legL', 'whole', HIP);
	place('legR', 'whole', right(HIP));
	place('kneeL', 'legL', KNEE);
	place('kneeR', 'legR', right(KNEE));
	place('tail', 'trunk', [parts[0]!.x, parts[0]!.y, shape.back]);
	place('tail2', 'tail', parts[1]!);
	place('tail3', 'tail2', parts[2]!);

	const index = new Uint16Array(count * 4);
	const weight = new Float32Array(count * 4);
	const colours = paint ? new Float32Array(count * 3) : null;
	for (let i = 0; i < count; i++) {
		const [x, y, z] = [at[i * 3]!, at[i * 3 + 1]!, at[i * 3 + 2]!];
		const side = Math.abs(x);
		const w: Partial<Record<Bone, number>> = {};
		let left = 1;
		const give = (name: Bone, part: number) => {
			w[name] = (w[name] ?? 0) + left * part;
			left *= 1 - part;
		};
		// The hair hangs lower than the neck, outside of the shoulders.
		give('head', ramp(NECK - 0.025 - 0.03 * ramp(0.09, 0.13, side), NECK + 0.03, y));
		const tail = isTail(y, z);
		if (tail > 0) {
			const far = (shape.back - z) / long;
			const third = ramp(0.45, 0.8, far) * tail;
			const second = ramp(0.12, 0.45, far) * tail;
			give('tail3', third);
			give('tail2', (second - third) / (1 - third || 1));
			give('tail', (tail - second) / (1 - second || 1));
		}
		const along = (side - SHOULDER[0]) * way.x + (y - SHOULDER[1]) * way.y;
		const arm = isArm[i] ? ramp(-0.012, 0.035, along) : 0;
		if (arm > 0) {
			const whose = x > 0 ? 'L' : 'R';
			const lower = ramp(0.085, 0.13, along) * arm;
			give(`elbow${whose}`, lower);
			give(`arm${whose}`, (arm - lower) / (1 - lower || 1));
		}
		// Under a skirt only the leg itself moves with the leg.
		const round = Math.hypot(side - HIP[0], z);
		const inside = Math.max(ramp(0.2, 0.17, y), ramp(0.075, 0.055, round));
		const leg = ramp(0.25, 0.2, y) * inside;
		if (leg > 0) {
			const mine = ramp(-0.008, 0.008, x);
			const low = ramp(0.16, 0.105, y);
			const rest = left;
			w.kneeL = rest * leg * low * mine;
			w.kneeR = rest * leg * low * (1 - mine);
			w.legL = rest * leg * (1 - low) * mine;
			w.legR = rest * leg * (1 - low) * (1 - mine);
			left = rest * (1 - leg);
		}
		const hips = ramp(0.33, 0.25, y);
		give('whole', hips);
		give('trunk', 1);
		const most = (Object.entries(w) as [Bone, number][]).sort((a, b) => b[1] - a[1]).slice(0, 4);
		const sum = most.reduce((s, [, v]) => s + v, 0);
		most.forEach(([name, v], k) => {
			index[i * 4 + k] = BONES.indexOf(name);
			weight[i * 4 + k] = v / sum;
			if (colours) {
				const c = new THREE.Color().setHSL((BONES.indexOf(name) * 0.381) % 1, 0.8, 0.5);
				colours[i * 3]! += (c.r * v) / sum;
				colours[i * 3 + 1]! += (c.g * v) / sum;
				colours[i * 3 + 2]! += (c.b * v) / sum;
			}
		});
	}
	const geometry = new THREE.BufferGeometry();
	geometry.setIndex(old.index);
	geometry.setAttribute('position', new THREE.BufferAttribute(at, 3));
	geometry.setAttribute('normal', new THREE.BufferAttribute(normals, 3));
	geometry.setAttribute('uv', old.attributes.uv!);
	geometry.setAttribute('skinIndex', new THREE.BufferAttribute(index, 4));
	geometry.setAttribute('skinWeight', new THREE.BufferAttribute(weight, 4));
	if (colours) geometry.setAttribute('color', new THREE.BufferAttribute(colours, 3));
	const mesh = new THREE.SkinnedMesh(
		geometry,
		paint ? new THREE.MeshLambertMaterial({ vertexColors: true }) : source.material
	);
	mesh.frustumCulled = false;
	mesh.add(rig.whole);
	rig.whole.updateMatrixWorld(true);
	mesh.bind(new THREE.Skeleton(BONES.map((name) => rig[name])));

	const turn = (name: Bone, [x, y, z]: V) =>
		rig[name].rotation.set(...([x, y, z].map(THREE.MathUtils.degToRad) as V), 'XYZ');
	/** Bends it, and puts its lower foot on the ground. */
	function take(pose: Pose) {
		turn('trunk', pose.trunk ?? [0, 0, 0]);
		turn('head', pose.head ?? [0, 0, 0]);
		for (const [s, whose, m] of [
			['L', 'left', 1],
			['R', 'right', -1]
		] as const) {
			const [x, y, z] = pose.arm?.[whose] ?? [0, 0, 0];
			turn(`arm${s}`, [x, y * m, -z * m]);
			turn(`elbow${s}`, [0, -(pose.elbow?.[whose] ?? 0) * m, 0]);
			const leg = pose.leg?.[whose] ?? [0, 0, 0];
			turn(`leg${s}`, [leg[0], leg[1] * m, leg[2] * m]);
			turn(`knee${s}`, [pose.knee?.[whose] ?? 0, 0, 0]);
		}
		const [up, aside] = pose.tail ?? [0, 0];
		const [up2, aside2] = pose.late ?? [0, 0];
		turn('tail', [up, aside, 0]);
		turn('tail2', [up2 / 2, aside2 / 2, 0]);
		turn('tail3', [up2 / 2, aside2 / 2, 0]);
		const [lean, sway, roll] = pose.lean ?? [0, 0, 0];
		turn('whole', [lean, sway, roll]);
		rig.whole.position.y = 0;
		mesh.rotation.y = THREE.MathUtils.degToRad(pose.yaw ?? 0);
		mesh.updateMatrixWorld(true);
		const low = Math.min(
			...(['kneeL', 'kneeR'] as const).flatMap((k) =>
				[-0.04, 0.07].map((z) => p.set(0, -KNEE[1], z).applyMatrix4(rig[k].matrixWorld).y)
			)
		);
		rig.whole.position.y = (pose.up ?? 0) - low;
		mesh.updateMatrixWorld(true);
	}
	return { mesh, take, long, tail: parts.map((v) => v.toArray().map((c) => +c.toFixed(3))) };
}

/** A picture is so wide and high, in heights of the model, with the feet a little above its edge. */
export const FRAME = { width: SHAPE * 1.1, height: 1.1, below: 0.03 };
export function stage() {
	const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true, preserveDrawingBuffer: true });
	renderer.setClearColor(0, 0);
	const scene = new THREE.Scene();
	scene.add(new THREE.HemisphereLight('#ffffff', '#cfd4e6', 2.9));
	const sun = new THREE.DirectionalLight('#fff4e6', 1.2);
	sun.position.set(1, 2, 3);
	scene.add(sun);
	const { width, height, below } = FRAME;
	const camera = new THREE.OrthographicCamera(-width / 2, width / 2, height - below, -below, -5, 5);
	camera.position.set(0, 0.12, 1);
	camera.lookAt(0, 0, 0);
	camera.position.set(0, 0, 0);
	return { renderer, scene, camera };
}
