import type { gsap as Gsap } from 'gsap';

/**
 * Ties the pictures inside an element to scrolling. GSAP is fetched here only, so a page without
 * a story never asks for it. The server renders every picture finished, so one that never starts
 * moving (no JavaScript, reduced motion, a failed download) still tells its part.
 */
export const story =
	(build: (gsap: typeof Gsap, root: HTMLElement) => void | (() => void)) => (root: HTMLElement) => {
		if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
		let media: gsap.MatchMedia | undefined;
		let gone = false;
		Promise.all([import('gsap'), import('gsap/ScrollTrigger')]).then(
			([{ gsap }, { ScrollTrigger }]) => {
				if (gone) return;
				gsap.registerPlugin(ScrollTrigger);
				media = gsap.matchMedia(root);
				// Ends, and puts everything back, when the visitor turns motion off.
				media.add('(prefers-reduced-motion: no-preference)', () => build(gsap, root));
			},
			() => {}
		);
		return () => {
			gone = true;
			media?.revert();
		};
	};

/** Selectors in `build` are looked up inside the element only. */
export const scrub = (build: (timeline: gsap.core.Timeline) => void, start = 'top 85%', end = 'center 45%') =>
	// A short lag makes the picture settle instead of stopping with the wheel.
	story((gsap, trigger) =>
		build(gsap.timeline({ defaults: { ease: 'none' }, scrollTrigger: { trigger, start, end, scrub: 0.6 } }))
	);
