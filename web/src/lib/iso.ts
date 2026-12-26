// The drawings share the logo's view: a cube seen corner-on, 40 wide, its edges falling 1 in 2.
// x runs down to the right, y down to the left, z up. Draw what is behind first.
export const point = (x: number, y: number, z = 0) => `${20 * (x - y)} ${10 * (x + y) - 20 * z}`;
export const at = (x: number, y: number, z = 0) => `translate(${point(x, y, z)})`;

/** The edges of a unit cube at the origin, which keep neighbours in a pile apart. */
export const EDGES = 'M0-20 20-10V10L0 20-20 10V-10ZM-20-10 0 0 20-10M0 0V20';

/** Colours of the top, the left and the right of a block. */
export const TONES = {
	wood: ['#c98f5c', '#8a5a34', '#6f4527'],
	orange: ['var(--strap)', 'var(--strap-dim)', 'color-mix(in srgb, var(--strap-dim), black 18%)'],
	steel: ['#a3a9ae', '#6d747a', '#555b60'],
	dark: ['#5a6066', '#3e4348', '#2f3337'],
	moss: ['#9dbd7f', '#668a4f', '#4d6b3b'],
	slate: ['#8fb2c9', '#557b95', '#406075'],
	plum: ['#bf9fc3', '#84638b', '#674b6d'],
	ochre: ['#e9c468', '#b68d2e', '#8c6b1f']
} as const;
export type Tone = keyof typeof TONES;
