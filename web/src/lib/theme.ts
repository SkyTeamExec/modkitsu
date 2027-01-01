import { play } from '#lib/motion.ts';

const device = () => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
export const theme = () => document.documentElement.dataset.theme || device();

/** How far each column of the curtain hangs behind, in blocks. */
const STEPS = [3, 1, 2, 0, 2, 4, 3, 1, 0, 2, 1, 3];
const BLOCK = 28; // px
const HANG = Math.max(...STEPS) * BLOCK;

/** The shape of what is seen of the new theme, before and after: night comes down, day comes up. */
export function curtain(night: boolean): [from: string, to: string] {
	const shape = (done: boolean) => {
		const edge = STEPS.flatMap((step, i) => {
			const y = night
				? `calc(${done ? 100 : 0}% + ${step * BLOCK - (done ? 0 : HANG)}px)`
				: `calc(${done ? 0 : 100}% + ${(done ? 0 : HANG) - step * BLOCK}px)`;
			return [`${(i * 100) / STEPS.length}% ${y}`, `${((i + 1) * 100) / STEPS.length}% ${y}`];
		});
		const wall = night ? ['100% 0%', '0% 0%'] : ['100% 100%', '0% 100%'];
		return `polygon(${[...edge, ...wall].join(', ')})`;
	};
	return [shape(false), shape(true)];
}

/** The other theme, as a curtain of blocks. Back at the device's own, it follows that again. */
export async function switchTheme() {
	const root = document.documentElement;
	const next = theme() === 'dark' ? 'light' : 'dark';
	const change = () => {
		const own = next === device();
		root.dataset.theme = own ? '' : next;
		// hooks.server.ts reads it, for the first paint.
		document.cookie = `theme=${own ? '' : next}; path=/; max-age=${own ? 0 : 31_536_000}; samesite=lax`;
	};
	if (!document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches)
		return change();
	root.dataset.move = 'theme';
	const transition = document.startViewTransition(change);
	try {
		await transition.ready;
		root.animate(
			{ clipPath: curtain(next === 'dark') },
			{ duration: 800, easing: 'cubic-bezier(0.6, 0, 0.3, 1)', pseudoElement: '::view-transition-new(root)' }
		);
		const light = document.querySelector(next === 'dark' ? '.moon' : '.sun');
		if (light) play(light, { transform: ['translateY(70vh)', 'translateY(0vh)'] }, 'slow');
	} catch {
		// The browser skipped the picture, not the change.
	}
	await transition.finished.catch(() => {});
	delete root.dataset.move;
}
