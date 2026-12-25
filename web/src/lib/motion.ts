import { animate } from 'motion/mini';

// Small answers to what a person just did. An element moved here has no CSS transition and no GSAP.
export function play(element: Element, keyframes: Parameters<typeof animate>[1], duration = 0.2) {
	if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
	animate(element, keyframes, { duration, ease: 'easeOut' });
}
