import type { Act } from './brain.ts';

/** What dev/mascot.ts drew: so many pictures side by side in one file, for one round of a movement. */
export const FRAMES = {
	...{ idle: 20, walk: 16, run: 16, look: 20, watch: 16 },
	...{ wave: 16, jump: 16, nap: 16, spin: 20, stretch: 20 },
	...{ turn: 8, held: 16 }
};
export type Clip = keyof typeof FRAMES;
/** Single pictures, larger. */
export type Still = 'hello' | 'lost' | 'empty' | 'carry';
/** How wide a picture is for its height. */
export const SHAPE = 0.98 / 1.1;

/** What each behaviour looks like, and how many seconds one round takes. Feet keep up with the ground. */
export const PLAYS: Record<Act, [Clip, number]> = {
	sit: ['idle', 2.6],
	walk: ['walk', 0.95],
	trot: ['run', 0.68],
	stalk: ['walk', 1.2],
	flee: ['run', 0.38],
	pounce: ['jump', 0.75],
	jump: ['jump', 0.7],
	sniff: ['look', 2.6],
	puzzled: ['look', 2.2],
	scratch: ['wave', 1.1],
	happy: ['wave', 0.8],
	stretch: ['stretch', 1.8],
	sleep: ['nap', 3.4],
	spin: ['spin', 0.95],
	watch: ['watch', 2.6]
};
