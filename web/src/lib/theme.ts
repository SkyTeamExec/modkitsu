import { play } from '#lib/motion.ts';

const device = () => (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
export const theme = () => document.documentElement.dataset.theme || device();

/** The other theme, opening as a circle around (x, y). Back at the device's own, it follows that again. */
export async function switchTheme(x: number, y: number) {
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
		const reach = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
		root.animate(
			{ clipPath: [`circle(0 at ${x}px ${y}px)`, `circle(${reach}px at ${x}px ${y}px)`] },
			{ duration: 700, easing: 'cubic-bezier(0.5, 0, 0.2, 1)', pseudoElement: '::view-transition-new(root)' }
		);
		const light = document.querySelector(next === 'dark' ? '.moon' : '.sun');
		if (light) play(light, { transform: ['translateY(70vh)', 'translateY(0vh)'] }, 'slow');
	} catch {
		// The browser skipped the picture, not the change.
	}
	await transition.finished.catch(() => {});
	delete root.dataset.move;
}
