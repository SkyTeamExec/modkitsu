// What a player in the preview does by itself: it breathes, shifts its weight, looks around or after the
// pointer, and now and then does something. All of it is a pose to go for; springs take each joint there,
// so that one thing flows into the next.
import { still, type Pose } from './pose.ts';

export type Act = 'wave' | 'hop' | 'stretch' | 'scout' | 'march' | 'cheer';
/** What it does unasked. */
const OWN: Act[] = ['wave', 'stretch', 'scout', 'march', 'cheer'];

const within = (n: number, most: number) => Math.max(-most, Math.min(most, n));
/** From 0 to 1 between two moments, gently. */
const rise = (t: number, from: number, to: number) => {
	const x = Math.max(0, Math.min(1, (t - from) / (to - from)));
	return x * x * (3 - 2 * x);
};
/** Up at the start and down at the end of something that takes `long` seconds. */
const during = (t: number, long: number, slope = 0.5) => rise(t, 0, slope) - rise(t, long - slope, long);

/** `p` is how it would stand anyway; `t` in seconds from the start. */
const ACTS: Record<Act, { long: number; do: (p: Pose, t: number) => void }> = {
	wave: {
		long: 2.6,
		do(p, t) {
			p['right arm'] = [-0.15, 0, -2.45, 0.25 + 0.4 * Math.sin(t * 10)];
			p.head[2] -= 0.12;
			p.body[2] -= 0.05;
			p.whole[0] += 0.5;
		}
	},
	hop: {
		long: 0.95,
		do(p, t) {
			const air = Math.max(0, Math.sin(((t - 0.22) / 0.45) * Math.PI)) * Number(t < 0.67);
			p.whole[1] =
				2.2 * (rise(t, 0, 0.15) - rise(t, 0.18, 0.3)) + 1.6 * (rise(t, 0.62, 0.7) - rise(t, 0.72, 0.9));
			p.whole[2] = 2.6 * air;
			p['right arm'][2] -= 0.9 * air;
			p['left arm'][2] += 0.9 * air;
			p['right leg'][3] = 0.5 * air;
			p['left leg'][3] = 0.7 * air;
		}
	},
	stretch: {
		long: 3.4,
		do(p, t) {
			const up = during(t, 3.4, 0.8);
			const tilt = 0.12 * Math.sin((t - 0.8) * 1.8) * up;
			p['right arm'] = [-0.25 * up, 0, -2.75 * up - 0.06, 0.5 * (1 - up)];
			p['left arm'] = [-0.25 * up, 0, 2.75 * up + 0.06, 0.5 * (1 - up)];
			p.body = [-0.1 * up, 0, tilt, 0];
			p.head[0] -= 0.3 * up;
		}
	},
	scout: {
		long: 3.8,
		do(p, t) {
			const up = during(t, 3.8);
			const far = 0.75 * Math.sin((t - 0.4) * 1.75) * up;
			// A hand above the eyes.
			p['left arm'] = [-1.75 * up, -0.55 * up, 0.35 * up, 1.75 * up];
			p.head = [-0.06 * up, far, 0, 0];
			p.body[1] = far * 0.35;
			p.whole[1] += 0.4 * up;
		}
	},
	march: {
		long: 2.8,
		do(p, t) {
			const step = Math.sin(t * 7) * during(t, 2.8, 0.35);
			const [right, left] = [Math.max(0, step), Math.max(0, -step)];
			p['right leg'] = [-0.75 * right, 0, 0, 1 * right];
			p['left leg'] = [-0.75 * left, 0, 0, 1 * left];
			p['right arm'] = [0.6 * step, 0, -0.08, 0.35];
			p['left arm'] = [-0.6 * step, 0, 0.08, 0.35];
			p.whole[0] = step * 0.5;
			p.head[0] -= 0.05;
		}
	},
	cheer: {
		long: 2.2,
		do(p, t) {
			const up = during(t, 2.2, 0.3);
			const pump = Math.abs(Math.sin(t * 6)) * up;
			p['right arm'] = [-0.3 * up, 0, -(1.9 + 0.35 * pump) * up, 1.1 * up - 0.5 * pump];
			p['left arm'] = [-0.3 * up, 0, (1.9 + 0.35 * pump) * up, 1.1 * up - 0.5 * pump];
			p.whole[1] += 0.9 * (1 - pump) * up;
			p.head[0] -= 0.12 * up;
		}
	}
};

/** How fast a spring follows. The faster ones are for what must hit the ground in time. */
const PACE = 9;
const QUICK = 24;

export class Life {
	/** Where the pointer is, as the head would have to turn; nothing while there is none to look at. */
	look: { turn: number; down: number } | undefined;
	#random: () => number;
	#time: number;
	#pose = still();
	#speed = still();
	#act: { name: Act; at: number } | undefined;
	#rest = 1.5;
	#last: Act | undefined;
	#weight = { to: 1, left: 4 };
	#glance = { turn: 0, down: 0, left: 2 };

	constructor(random = Math.random) {
		this.#random = random;
		// Two beside each other do not breathe as one.
		this.#time = random() * 60;
	}
	play(name: Act) {
		this.#act = { name, at: 0 };
		this.#last = name;
	}
	/** Goes on by `seconds`. `turning` is how fast somebody turns it, in radians a second. */
	step(seconds: number, turning = 0): Pose {
		// Short steps: a spring jumps out of its place over long ones.
		for (let left = Math.min(seconds, 0.1); left > 1e-6; left -= 1 / 120)
			this.#tick(Math.min(left, 1 / 120), within(turning, 12));
		return structuredClone(this.#pose);
	}
	#between = (from: number, to: number) => from + (to - from) * this.#random();
	#tick(dt: number, turning: number) {
		this.#time += dt;
		const goal = this.#idle(dt);
		if (this.#act) {
			const { name } = this.#act;
			const at = (this.#act.at += dt);
			if (at < ACTS[name].long) ACTS[name].do(goal, at);
			else {
				this.#act = undefined;
				this.#rest = this.#between(3, 7);
			}
		} else if ((this.#rest -= dt) < 0) {
			const others = OWN.filter((a) => a !== this.#last);
			this.play(others[Math.floor(this.#random() * others.length)]!);
		}
		// What hangs is thrown outwards.
		goal['right arm'][2] -= Math.abs(turning) * 0.045;
		goal['left arm'][2] += Math.abs(turning) * 0.045;
		goal.cape = 0.06 + Math.abs(turning) * 0.08 + goal.whole[2] * 0.12 + 0.04 * Math.sin(this.#time * 1.1);

		const spring = (now: number[], speed: number[], to: number[], pace: number) => {
			for (const i of now.keys()) {
				speed[i]! += ((to[i]! - now[i]!) * pace * pace - 2 * 0.8 * pace * speed[i]!) * dt;
				now[i]! += speed[i]! * dt;
			}
		};
		const { cape, whole, ...joints } = goal;
		for (const part of Object.keys(joints) as (keyof typeof joints)[])
			spring(this.#pose[part], this.#speed[part], joints[part], this.#act ? PACE * 1.4 : PACE);
		spring(this.#pose.whole, this.#speed.whole, whole, this.#act?.name === 'hop' ? QUICK : PACE);
		const [now, speed] = [[this.#pose.cape], [this.#speed.cape]];
		spring(now, speed, [cape], 5);
		[this.#pose.cape, this.#speed.cape] = [Math.max(0, now[0]!), speed[0]!];
		// Springs go a little too far, but not through the ground.
		for (const i of [1, 2]) this.#pose.whole[i] = Math.max(0, this.#pose.whole[i]!);
	}
	#idle(dt: number): Pose {
		const breath = Math.sin(this.#time * 1.6);
		const drift = (n: number) => Math.sin(this.#time * (0.31 + n * 0.07) + n * 2.1);
		if ((this.#weight.left -= dt) < 0)
			this.#weight = { to: -Math.sign(this.#weight.to) * this.#between(0.6, 1.1), left: this.#between(4, 9) };
		if ((this.#glance.left -= dt) < 0) {
			const away = this.#random() < 0.6;
			this.#glance = {
				turn: away ? this.#between(-0.55, 0.55) : 0,
				down: away ? this.#between(-0.12, 0.16) : 0,
				left: this.#between(1.2, 4)
			};
		}
		const { turn, down } = this.look ?? this.#glance;
		const side = this.#weight.to;
		const pose = still();
		pose.head = [within(down, 0.45) + 0.015 * breath, within(turn, 1) + 0.03 * drift(1), 0.03 * side, 0];
		pose.body = [0.015 * breath, within(turn, 1) * 0.15 + 0.03 * drift(2), 0.02 * side, 0];
		pose['right arm'] = [0.05 * drift(3), 0, -0.09 - 0.02 * breath, 0.16 + 0.05 * drift(4)];
		pose['left arm'] = [0.05 * drift(5), 0, 0.09 + 0.02 * breath, 0.16 + 0.05 * drift(6)];
		pose['right leg'][2] = -0.03;
		pose['left leg'][2] = 0.03;
		pose.whole = [0.7 * side, 0.06 - 0.03 * breath, 0];
		return pose;
	}
}
