// How the fox decides what to do. It knows nothing of the page: senses go in, a behaviour comes
// out, so its character can be tested. Walker.svelte gives it senses and a body.

export type Act =
	| 'sit' // looks about
	| 'walk'
	| 'trot'
	| 'sniff'
	| 'scratch'
	| 'stretch'
	| 'sleep'
	| 'spin' // after its own tail
	| 'stalk' // low, towards the hand
	| 'pounce'
	| 'flee'
	| 'watch' // what somebody writes
	| 'happy' // being petted
	| 'jump'
	| 'puzzled';
export type Senses = {
	/** Where it may stand, in pixels from the left. */
	from: number;
	to: number;
	/** The pointer: its place, how far it is, and its speed in pixels a second. */
	cursor: { x: number; near: number; speed: number } | null;
	/** Seconds since anybody did anything. */
	quiet: number;
	/** Somebody is writing in a search field. */
	typing: boolean;
	/** Foxes are up at night. */
	night: boolean;
};
type Needs = { energy: number; curiosity: number; play: number; fear: number };
export type Fox = {
	x: number;
	/** The way it looks. */
	facing: 1 | -1;
	act: Act;
	/** Seconds until it thinks again. */
	left: number;
	/** Where it is going. */
	target: number;
	needs: Needs;
};

const SPEED: Partial<Record<Act, number>> = { walk: 46, trot: 110, stalk: 38, pounce: 300, flee: 430 };
const clamp = (n: number, low = 0, high = 1) => Math.min(high, Math.max(low, n));

export const wake = (x: number): Fox => ({
	...{ x, facing: 1, act: 'sit', left: 1.5, target: x },
	needs: { energy: 0.8, curiosity: 0.6, play: 0.4, fear: 0 }
});

const act = (fox: Fox, what: Act, left: number, target = fox.x): Fox => ({
	...fox,
	act: what,
	left,
	target,
	facing: target === fox.x ? fox.facing : target > fox.x ? 1 : -1
});

/** Things that happen to it from one moment to the next. */
export function startle(fox: Fox, what: 'pet' | 'download' | 'nothing'): Fox {
	const { needs } = fox;
	if (what === 'pet') {
		const calmer = { ...needs, fear: needs.fear * 0.4, play: clamp(needs.play + 0.1) };
		return act({ ...fox, needs: calmer }, 'happy', 2.2);
	}
	return what === 'download' ? act(fox, 'jump', 1.4) : act(fox, 'puzzled', 3);
}

/** How the needs drift with what it is doing. Per second. */
function live({ act, needs }: Fox, { cursor, night }: Senses, dt: number): Needs {
	const effort = { sleep: -0.05, sit: -0.004, flee: 0.05, trot: 0.02, pounce: 0.03, spin: 0.03 }[
		act as string
	];
	const seen = cursor && cursor.near < 500 ? 0.02 : 0;
	return {
		energy: clamp(needs.energy - (effort ?? 0.008) * (night && act !== 'sleep' ? 0.5 : 1) * dt),
		curiosity: clamp(needs.curiosity + (act === 'sniff' || act === 'watch' ? -0.12 : 0.015 + seen) * dt),
		play: clamp(
			needs.play + (act === 'pounce' || act === 'spin' ? -0.35 : act === 'sleep' ? 0.004 : 0.012 + seen) * dt
		),
		fear: clamp(needs.fear - (act === 'happy' ? 0.3 : 0.08) * dt)
	};
}

/** What calls loudest gets done. A little chance keeps it from being a machine. */
function decide(fox: Fox, senses: Senses, random: () => number): Fox {
	const { energy, curiosity, play, fear } = fox.needs;
	const { cursor, from, to, quiet, typing } = senses;
	const width = to - from;
	const roam = (reach: number) => {
		// Not where it stands, and rather towards the middle than along the wall.
		const pull = (from + width / 2 - fox.x) / width;
		return clamp(fox.x + (random() - 0.5 + pull * 0.6) * 2 * reach, from, to);
	};
	const slow = cursor && cursor.speed > 60 && cursor.speed < 700;
	const wishes: [number, () => Fox][] = [
		[0.35, () => act(fox, 'sit', 2 + random() * 4)],
		[0.3 + energy * 0.35, () => act(fox, 'walk', 12, roam(420))],
		[energy * play * 0.75, () => act(fox, 'trot', 8, roam(900))],
		[curiosity * 0.8, () => act(fox, 'sniff', 1.8 + random() * 2)],
		[0.34, () => act(fox, 'scratch', 1.6)],
		[energy * play * 0.6, () => act(fox, 'spin', 1.9)],
		[(1 - energy) * (quiet > 15 ? 1.6 : 0.6) - 0.2, () => act(fox, 'sleep', 14 + random() * 20)],
		[typing ? 1.6 : 0, () => act(fox, 'watch', 1.5)],
		[
			slow && cursor.near < 420 ? play * 1.7 * (1 - fear) : 0,
			() => act(fox, 'stalk', 2.5, clamp(cursor!.x, from, to))
		]
	];
	const [, go] = wishes
		.map(([call, go]) => [call * (0.55 + random() * 0.9), go] as const)
		.reduce((best, wish) => (wish[0] > best[0] ? wish : best));
	return go();
}

export function think(before: Fox, senses: Senses, dt: number, random: () => number = Math.random): Fox {
	const { from, to, cursor, typing } = senses;
	const fox: Fox = { ...before, left: before.left - dt, needs: live(before, senses, dt) };
	fox.x = clamp(fox.x, from, to);
	fox.target = clamp(fox.target, from, to);

	const pace = SPEED[fox.act];
	if (pace) {
		const way = fox.target - fox.x;
		const step = Math.min(Math.abs(way), pace * dt);
		fox.x += Math.sign(way) * step;
		if (Math.abs(way) <= step + 0.5) fox.left = Math.min(fox.left, fox.act === 'pounce' ? fox.left : 0);
	}

	// Some things do not wait until it is done with what it does.
	if (cursor && cursor.near < 170 && cursor.speed > 1500 && fox.act !== 'flee' && fox.act !== 'happy') {
		const reach = 380 + random() * 200;
		let away = fox.x >= cursor.x ? 1 : -1;
		// Against the wall there is only the way past.
		if ((away > 0 ? to - fox.x : fox.x - from) < 140) away = -away;
		fox.needs.fear = clamp(fox.needs.fear + 0.35);
		return act(fox, 'flee', 3, clamp(fox.x + away * reach, from, to));
	}
	if (fox.act === 'sleep' && cursor && cursor.near < 120 && fox.needs.energy > 0.05)
		return act(fox, 'stretch', 1.8);
	if (typing && ['sit', 'walk', 'sniff'].includes(fox.act)) return act(fox, 'watch', 1.5);
	if (fox.act === 'stalk' && cursor && Math.abs(fox.target - fox.x) < 110 && fox.left > 0)
		return act(fox, 'pounce', 0.75, fox.target);

	if (fox.left > 0) return fox;
	if (fox.act === 'sleep') return act(fox, 'stretch', 1.8);
	// It looks back at what scared it.
	if (fox.act === 'flee') return act({ ...fox, facing: fox.facing === 1 ? -1 : 1 }, 'sit', 2);
	return decide(fox, senses, random);
}
