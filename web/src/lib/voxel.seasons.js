/* eslint-disable @typescript-eslint/ban-ts-comment */
// @ts-nocheck: data and block placing for voxel.js.
// What the island wears in each season of lib/season.ts: other colours, another kind of tree,
// things standing around, another sky by day and night, and something falling or rising.

/** A stack of blocks from the ground up. */
const post = (w, x, y, z, colours) => colours.forEach((c, i) => w.set(x, y + i, z, c));

const pumpkin = (w, x, y, z) => {
	w.set(x, y, z, 'pumpkin');
	w.set(x + 1, y, z, 'pumpkin');
	w.lamp(x, y, z + 1, 'flame');
	w.set(x + 1, y, z + 1, 'pumpkin');
	w.set(x, y + 1, z, 'wood');
};

const lantern = (w, x, y, z, c = 'red') => {
	post(w, x, y, z, ['wood', 'wood', 'wood']);
	w.set(x + 1, y + 2, z, 'wood');
	w.lamp(x + 1, y + 1, z, c);
};

const balloon = (w, x, y, z, c) => {
	for (let i = 0; i < 4; i++) w.set(x, y + i, z, 'white');
	for (const dx of [0, 1]) for (const dy of [4, 5]) for (const dz of [0, 1]) w.set(x + dx, y + dy, z + dz, c);
};

const cake = (w, x, y, z, icing) => {
	for (let i = 0; i < 4; i++)
		for (let k = 0; k < 4; k++) {
			post(w, x + i, y, z + k, ['sponge', icing, 'white']);
			if ((i + k) % 3 === 0) w.set(x + i, y + 3, z + k, 'red');
		}
	w.set(x + 1, y + 3, z + 2, 'white');
	w.lamp(x + 1, y + 4, z + 2, 'flame');
};

const flag = (w, x, y, z, c) => {
	post(w, x, y, z, ['wood', 'wood', 'wood', 'wood', 'wood']);
	for (const i of [1, 2]) for (const j of [3, 4]) w.set(x + i, y + j, z, c);
};

export const LOOKS = {
	snow: {
		colours: { grass: '#eef6fb', grass2: '#d9e9f3', leaf: '#2f6b52', leaf2: '#eaf4fa', flower: '#c8443c' },
		tree: 'pine',
		frozen: true,
		sky: { horizon: '#dceaf2', zenith: '#6fa9d6' },
		drift: { colours: ['#ffffff'], fall: -1.6, count: 260 },
		decorate(w, y) {
			// A snowman, and a tree with lights.
			const [sx, sz] = [9, 0];
			for (const [dx, dz] of [
				[0, 0],
				[1, 0],
				[0, 1],
				[1, 1]
			])
				w.set(sx + dx, y(sx, sz), sz + dz, 'white');
			post(w, sx, y(sx, sz) + 1, sz, ['white', 'white', 'dark']);
			w.set(sx, y(sx, sz) + 2, sz + 1, 'pumpkin');
			for (const [i, [dx, dy, dz]] of [
				[-1, 2, 2],
				[2, 3, 0],
				[0, 5, 1],
				[1, 2, -1]
			].entries())
				w.lamp(8 + dx, y(8, -5) + dy, -5 + dz, i % 2 ? 'red' : 'gold');
		}
	},
	lunar: {
		colours: {
			leaf: '#d2486a',
			leaf2: '#f08ba0',
			roof: '#a4201a',
			roof2: '#e3a83a',
			crate: '#b3271e',
			strap: '#f2c04c'
		},
		sky: { horizon: '#fbd9b8', zenith: '#d96a5a', horizonNight: '#3a1420', zenithNight: '#12060f' },
		drift: { colours: ['#ff5a36', '#ffc14d'], fall: 0.8, count: 60, size: 0.5 },
		decorate(w, y) {
			for (const [x, z] of [
				[8, 0],
				[-1, 9],
				[10, 6],
				[-6, 9]
			])
				lantern(w, x, y(x, z), z);
			// A red gate over the path.
			for (const x of [-3, 1]) post(w, x, y(x, 7), 7, ['red', 'red', 'red', 'red']);
			for (let x = -4; x <= 2; x++) w.set(x, y(-3, 7) + 4, 7, x % 2 ? 'gold' : 'red');
		}
	},
	spring: {
		colours: { grass: '#7fc95c', grass2: '#9ad873', leaf: '#f4a3bd', leaf2: '#fcd3de' },
		flowers: 150,
		sky: { horizon: '#e4f4f6', zenith: '#6cc3e8' },
		drift: { colours: ['#ffb7cc', '#ffe3ec'], fall: -0.9, count: 150 }
	},
	summer: {
		colours: { grass: '#8cbb3f', grass2: '#a5ca48', sand: '#f0d58c' },
		sky: { horizon: '#fdf0c4', zenith: '#2f9bdc' },
		drift: { colours: ['#ffe45c'], fall: 0.15, count: 70 },
		decorate(w, y) {
			for (const [x, z] of [
				[9, -1],
				[11, 0],
				[8, 1],
				[10, 2],
				[-6, 9],
				[-4, 10]
			]) {
				const h = y(x, z);
				post(w, x, h, z, ['leaf', 'leaf']);
				for (const dx of [-1, 0, 1])
					for (const dy of [1, 2, 3]) if (dx || dy !== 2) w.set(x + dx, h + dy + 1, z, 'gold');
				w.set(x, h + 3, z, 'wood');
			}
		}
	},
	autumn: {
		colours: {
			grass: '#b59a3e',
			grass2: '#c9ac48',
			leaf: '#d2601f',
			leaf2: '#eda22a',
			roof: '#6e3a1c',
			roof2: '#93501f'
		},
		sky: { horizon: '#f8dfb6', zenith: '#7fa6c4' },
		drift: { colours: ['#e0701f', '#c23b22', '#eda22a'], fall: -1.1, count: 130 },
		decorate(w, y) {
			for (const [x, z] of [
				[9, 0],
				[-4, 9]
			])
				pumpkin(w, x, y(x, z), z);
		}
	},
	halloween: {
		colours: {
			grass: '#57673f',
			grass2: '#667445',
			dirt: '#5a3d33',
			stone: '#4d4860',
			stone2: '#3a3650',
			roof: '#4a2a6a',
			roof2: '#6b3f94',
			win: '#ff9d2e'
		},
		tree: 'bare',
		sky: { horizon: '#f2a36b', zenith: '#4a2f72', horizonNight: '#2a1440', zenithNight: '#08040f' },
		drift: { colours: ['#1c1026'], fall: 0.3, sway: 5, count: 40, size: 0.55 },
		decorate(w, y) {
			for (const [x, z] of [
				[9, -1],
				[-5, 8],
				[0, 10],
				[10, 5],
				[-12, 2]
			])
				pumpkin(w, x, y(x, z), z);
			for (const [x, z] of [
				[7, -5],
				[10, -4],
				[12, -2]
			]) {
				for (const dx of [0, 1]) post(w, x + dx, y(x, z), z, ['stone', 'stone']);
				w.set(x, y(x, z) + 2, z, 'stone2');
			}
		}
	},
	newyear: {
		colours: { roof: '#1f2a66', roof2: '#e0ac3c', crate: '#28347a', strap: '#ffcf55' },
		sky: { horizon: '#c7c4ee', zenith: '#33408f', horizonNight: '#171b46', zenithNight: '#05061a' },
		drift: { colours: ['#ffcf55', '#ff6f91', '#6fd3ff', '#9be36d'], fall: -1.3, count: 220 },
		decorate(w, y) {
			balloon(w, 9, y(9, 0), 0, 'gold');
			balloon(w, -5, y(-5, 9), 9, 'pink');
			balloon(w, 11, y(11, 5), 5, 'blue');
			for (const [x, z, c] of [
				[7, -5, 'pink'],
				[-12, 2, 'blue'],
				[0, 11, 'gold']
			])
				w.lamp(x, y(x, z) + 6, z, c);
		}
	},
	ramadan: {
		colours: {
			leaf: '#2f8a55',
			leaf2: '#46a566',
			roof: '#136a55',
			roof2: '#e0ac3c',
			grass: '#8fae57',
			sand: '#e8cf94'
		},
		tree: 'palm',
		sky: { horizon: '#f6e4bd', zenith: '#2f8f8a', horizonNight: '#0f3a3a', zenithNight: '#04141a' },
		drift: { colours: ['#ffd76a'], fall: -0.25, count: 70, size: 0.3 },
		decorate(w, y) {
			for (const [x, z] of [
				[8, 0],
				[-1, 9],
				[10, 6]
			])
				lantern(w, x, y(x, z), z, 'gold');
			// A crescent and its star in the sky, over the house.
			for (let i = -4; i <= 4; i++)
				for (let j = -4; j <= 4; j++)
					if (Math.hypot(i, j) <= 4.2 && Math.hypot(i - 2, j - 1) > 3.3) w.lamp(-6 + i, 17 + j, -8, 'gold');
			w.lamp(-2, 19, -8, 'gold');
		}
	},
	earth: {
		colours: { grass: '#5cb35a', grass2: '#79c766', cloth: '#2d8abb' },
		flowers: 90,
		sky: { horizon: '#ddf3ea', zenith: '#3f9fd6' },
		drift: { colours: ['#ffffff', '#c8f0a8'], fall: 0.35, count: 90 },
		decorate(w, y) {
			// A windmill, and rows of seedlings.
			const h = y(9, -3);
			post(w, 9, h, -3, ['white', 'white', 'white', 'white', 'white', 'white', 'white', 'white']);
			for (let i = 1; i <= 4; i++)
				for (const [dx, dy] of [
					[i, 0],
					[-i, 0],
					[0, i],
					[0, -i]
				])
					w.set(9 + dx, h + 7 + dy, -2, 'cloth');
			for (let x = -7; x <= -2; x += 2) for (const z of [8, 10]) w.set(x, y(x, z), z, 'leaf2');
		}
	},
	minecraft: {
		colours: { grass: '#5fa53a', grass2: '#74b844', dirt: '#86603f' },
		sky: { horizon: '#cfe6ff', zenith: '#6f9bff' },
		drift: { colours: ['#5fa53a', '#86603f', '#6d7780'], fall: -1.2, count: 70, size: 0.6 },
		decorate(w, y) {
			cake(w, 10, y(11, 4), 3, 'sponge');
			// A pickaxe stuck in the ground.
			const h = y(-4, 9);
			for (let i = 0; i < 6; i++) w.set(-4 + i, h + i, 9, 'wood');
			for (const [dx, dy] of [
				[3, 7],
				[4, 7],
				[5, 6],
				[6, 5],
				[7, 4],
				[7, 3]
			])
				w.set(-4 + dx, h + dy - 1, 9, 'ice');
		}
	},
	anniversary: {
		colours: { roof: '#6b3fa0', roof2: '#f27a24', leaf: '#d9681c', leaf2: '#8b5fc4' },
		sky: { horizon: '#ffd9bd', zenith: '#7a63c8', horizonNight: '#2b1a45', zenithNight: '#0b0618' },
		drift: { colours: ['#ff9d2e', '#b78cff'], fall: 0.7, count: 110, size: 0.3 },
		decorate(w, y) {
			cake(w, 10, y(11, 4), 3, 'pink');
			balloon(w, -5, y(-5, 9), 9, 'strap');
			balloon(w, 9, y(9, -4), -4, 'crystal');
			flag(w, -2, y(-2, 9), 9, 'strap');
		}
	}
};
