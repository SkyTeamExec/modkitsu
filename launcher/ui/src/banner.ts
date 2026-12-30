// A landscape of blocks, drawn from a word: the same word gives the same picture, and no two are alike
// in more than their kind. Ours alone: nothing of the game's is in it.
export type Block = [x: number, y: number, w: number, h: number, fill: string, opacity?: number];
export type Scene = {
	kind: string;
	sky: [top: string, bottom: string];
	blocks: Block[];
};

export const WIDTH = 320;
export const HEIGHT = 120;
const STEP = 8;

type Tree = 'round' | 'pine' | 'cactus' | 'mushroom' | 'crystal' | 'post';
type Kind = {
	sky: [string, string];
	far: string;
	top: string;
	ground: string;
	/** Stem and crown of what grows there. */
	stem: string;
	crown: [string, string];
	tree: Tree;
	light: string;
	/** Stars, or what floats in the air. */
	specks?: string;
	water?: string;
};

const KINDS: Record<string, Kind> = {
	meadow: {
		sky: ['#6fb8f0', '#cdeafd'],
		far: '#8fc7a4',
		top: '#6cbf4b',
		ground: '#8a5a37',
		stem: '#6b4326',
		crown: ['#3f9142', '#57ab4e'],
		tree: 'round',
		light: '#fff3b0'
	},
	forest: {
		sky: ['#4f9bc4', '#bfe3df'],
		far: '#3f7a5c',
		top: '#4f9a3c',
		ground: '#6e452a',
		stem: '#4d2f1b',
		crown: ['#245c35', '#2f7342'],
		tree: 'pine',
		light: '#fdf0c4'
	},
	blossom: {
		sky: ['#f6a9c2', '#ffe4d8'],
		far: '#c99bbf',
		top: '#8cc866',
		ground: '#8f5f43',
		stem: '#6d3f3a',
		crown: ['#f28cb8', '#ffb4d0'],
		tree: 'round',
		light: '#fff6e6',
		specks: '#ffd1e2'
	},
	desert: {
		sky: ['#f4b860', '#ffe6b0'],
		far: '#dd9a58',
		top: '#f0cf85',
		ground: '#c9924f',
		stem: '#3f8a4a',
		crown: ['#4a9d55', '#5cb366'],
		tree: 'cactus',
		light: '#fffbe0'
	},
	mesa: {
		sky: ['#e8745c', '#ffc58f'],
		far: '#a8473c',
		top: '#cf6b3b',
		ground: '#8e3f2c',
		stem: '#5b3a2a',
		crown: ['#7c8f3a', '#97a84a'],
		tree: 'cactus',
		light: '#ffe0a8'
	},
	snow: {
		sky: ['#8fb4d9', '#e8f3fb'],
		far: '#a9c2da',
		top: '#f4fbff',
		ground: '#8da3bd',
		stem: '#4b3427',
		crown: ['#2e5b52', '#e6f2f7'],
		tree: 'pine',
		light: '#ffffff',
		specks: '#ffffff'
	},
	ocean: {
		sky: ['#4da9e8', '#c4ecff'],
		far: '#6cb2c9',
		top: '#f1d993',
		ground: '#c7a262',
		stem: '#7a4f2c',
		crown: ['#3c9a5a', '#56b56f'],
		tree: 'round',
		light: '#fff0a6',
		water: '#2f7fc4'
	},
	night: {
		sky: ['#101a3c', '#3b4a80'],
		far: '#26365c',
		top: '#356b4a',
		ground: '#33261f',
		stem: '#2b1c12',
		crown: ['#1d4433', '#28573f'],
		tree: 'pine',
		light: '#e9edff',
		specks: '#f4f6ff'
	},
	cave: {
		sky: ['#17141f', '#2d2838'],
		far: '#3b3547',
		top: '#575165',
		ground: '#2a2532',
		stem: '#6a5d86',
		crown: ['#59d2c8', '#b58cff'],
		tree: 'crystal',
		light: '#ffcf6b',
		specks: '#8ff0e4'
	},
	ember: {
		sky: ['#3a0f18', '#a8332a'],
		far: '#5d1f22',
		top: '#8c2f2c',
		ground: '#43181b',
		stem: '#2a1414',
		crown: ['#ff9d3c', '#ffd166'],
		tree: 'post',
		light: '#ffc46b',
		specks: '#ffb057'
	},
	glade: {
		sky: ['#5b4d8c', '#c3a9d8'],
		far: '#6d5a86',
		top: '#8b7a9e',
		ground: '#584462',
		stem: '#e8dcc8',
		crown: ['#c8453f', '#e06a5c'],
		tree: 'mushroom',
		light: '#ffeecb',
		specks: '#f3e3ff'
	},
	dusk: {
		sky: ['#43406f', '#f49a6c'],
		far: '#6b4c6e',
		top: '#5f8a45',
		ground: '#4f3327',
		stem: '#3b2517',
		crown: ['#355f36', '#437541'],
		tree: 'round',
		light: '#ffd49a'
	}
};
export const KIND_NAMES = Object.keys(KINDS);

/** Numbers from 0 to 1 that follow from the word. */
function numbers(seed: string) {
	let a = 2166136261;
	for (let i = 0; i < seed.length; i++) a = Math.imul(a ^ seed.charCodeAt(i), 16777619);
	return () => {
		a = (a + 0x6d2b79f5) | 0;
		let t = Math.imul(a ^ (a >>> 15), 1 | a);
		t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
		return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
	};
}

export function scene(seed: string): Scene {
	const random = numbers(seed);
	const whole = (from: number, to: number) => from + Math.floor(random() * (to - from + 1));
	const name = KIND_NAMES[whole(0, KIND_NAMES.length - 1)]!;
	const kind = KINDS[name]!;
	const blocks: Block[] = [];
	const add = (...block: Block) => blocks.push(block);

	if (kind.specks)
		for (let i = 0; i < 36; i++) add(whole(0, WIDTH), whole(0, 70), 2, 2, kind.specks, 0.35 + random() / 2);

	const [x, y] = [whole(24, WIDTH - 48), whole(8, 28)];
	add(x - 4, y - 4, 24, 24, kind.light, 0.25);
	add(x, y, 16, 16, kind.light);

	if (name !== 'cave' && name !== 'ember')
		for (let i = whole(1, 3); i > 0; i--) {
			const [cx, cy, long] = [whole(0, WIDTH - 40), whole(6, 40), whole(3, 6)];
			add(cx, cy, long * STEP, STEP, '#ffffff', 0.55);
			add(cx + STEP, cy - 4, (long - 2) * STEP, 4, '#ffffff', 0.55);
		}

	/** A row of columns that wanders up and down by one step at most. */
	const ridge = (low: number, high: number) => {
		let at = whole(low, high);
		return Array.from({ length: WIDTH / STEP }, () => {
			if (random() < 0.45) at = Math.max(low, Math.min(high, at + (random() < 0.5 ? -1 : 1)));
			return HEIGHT - at * STEP;
		});
	};
	ridge(4, 8).forEach((top, i) => add(i * STEP, top, STEP, HEIGHT - top, kind.far));
	// A cave has a roof.
	if (name === 'cave') ridge(1, 4).forEach((top, i) => add(i * STEP, 0, STEP, HEIGHT - top, kind.ground));

	const land = ridge(2, 4);
	// Where there is water, the land stops and begins again.
	const wet = kind.water ? [whole(6, 16), whole(12, 20)] : null;
	const sea = HEIGHT - 2 * STEP;
	const dry = (i: number) => !wet || i < wet[0]! || i >= wet[0]! + wet[1]!;
	land.forEach((top, i) => {
		if (!dry(i)) {
			add(i * STEP, sea, STEP, HEIGHT - sea, kind.water!);
			if (random() < 0.3) add(i * STEP, sea + whole(1, 3) * 3, STEP, 2, '#ffffff', 0.45);
			return;
		}
		add(i * STEP, top, STEP, HEIGHT - top, kind.ground);
		add(i * STEP, top, STEP, 5, kind.top);
		if (random() < 0.35) add(i * STEP + whole(0, 4), top + whole(8, 12), 4, 4, '#000000', 0.18);
	});

	for (let i = whole(0, 3); i < land.length - 1; i += whole(4, 8)) {
		if (!dry(i)) continue;
		const [cx, ground] = [i * STEP + STEP / 2, land[i]!];
		const [a, b] = kind.crown;
		const crown = random() < 0.5 ? a : b;
		const tall = whole(2, 4) * 5;
		if (kind.tree === 'round') {
			add(cx - 2, ground - tall, 4, tall, kind.stem);
			add(cx - 10, ground - tall - 10, 20, 12, crown);
			add(cx - 6, ground - tall - 16, 12, 6, crown);
		} else if (kind.tree === 'pine') {
			add(cx - 2, ground - 6, 4, 6, kind.stem);
			[18, 14, 10, 6, 2].forEach((w, n) => add(cx - w / 2, ground - 11 - n * 5, w, 5, n % 2 ? b : a));
		} else if (kind.tree === 'cactus') {
			add(cx - 3, ground - tall - 4, 6, tall + 4, crown);
			add(cx - 9, ground - tall + 4, 6, 4, crown);
			add(cx - 9, ground - tall - 2, 4, 6, crown);
		} else if (kind.tree === 'mushroom') {
			add(cx - 3, ground - tall, 6, tall, kind.stem);
			add(cx - 11, ground - tall - 6, 22, 7, crown);
			add(cx - 7, ground - tall - 11, 14, 5, crown);
			add(cx - 5, ground - tall - 8, 3, 3, kind.stem);
		} else if (kind.tree === 'crystal') {
			add(cx - 3, ground - tall, 6, tall, crown);
			add(cx + 3, ground - tall / 2, 4, tall / 2, a, 0.75);
			add(cx - 7, ground - tall / 3, 4, tall / 3, b, 0.75);
		} else {
			add(cx - 2, ground - tall, 4, tall, kind.stem);
			add(cx - 4, ground - tall - 8, 8, 8, crown);
			add(cx - 8, ground - tall - 12, 16, 16, kind.light, 0.18);
		}
	}
	return { kind: name, sky: kind.sky, blocks };
}
