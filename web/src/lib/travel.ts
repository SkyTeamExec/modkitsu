import { afterNavigate, onNavigate } from '$app/navigation';
import { play } from '#lib/motion.ts';
import { direction, visited } from '#lib/pages.ts';

/** The icon of a project in a list, which flies to the head of its page and home again. */
const iconOf = (url: URL) =>
	document.querySelector<HTMLElement>(`main li:has(a[href^="${CSS.escape(url.pathname)}"]) .project-icon`);

/** To be called by the layout: pages change over instead of being swapped. */
export function travel(main: () => HTMLElement) {
	const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
	let latest = 0;
	onNavigate(({ from, to, complete }) => {
		const mine = ++latest;
		const way = from && to && direction(from.url, to.url, visited(to.url));
		if (!way || !document.startViewTransition || still()) return;
		const root = document.documentElement;
		const mark = (url: URL) => {
			const icon = way === 'page' && /^\/projects\/[^/]+$/.test(url.pathname) ? iconOf(url) : null;
			if (icon) icon.style.viewTransitionName = 'project-icon';
			return icon;
		};
		// It fails when another navigation takes over; then there is nothing left to wait for.
		const over = complete.catch(() => {});
		return new Promise<void>((resolve) => {
			root.dataset.move = way;
			const leaving = mark(to.url);
			let arrived: HTMLElement | null = null;
			const transition = document.startViewTransition(async () => {
				// Somebody went elsewhere meanwhile, and that page is there already. SvelteKit would put
				// this one over it; it only does so once this is resolved.
				if (mine !== latest) return;
				resolve();
				await over;
				if (leaving) leaving.style.viewTransitionName = '';
				arrived = mark(from.url);
			});
			// Likewise a transition that a newer one replaced.
			transition.ready.catch(() => {});
			transition.finished
				.catch(() => {})
				.finally(() => {
					if (arrived) arrived.style.viewTransitionName = '';
					delete root.dataset.move;
				});
		});
	});
	afterNavigate(({ from, to, type }) => {
		// Browsers without view transitions.
		if (type === 'enter' || !from || !to || 'startViewTransition' in document) return;
		if (direction(from.url, to.url))
			play(main(), { opacity: [0, 1], transform: ['translateY(40px)', 'translateY(0px)'] }, 'soft');
	});
}
