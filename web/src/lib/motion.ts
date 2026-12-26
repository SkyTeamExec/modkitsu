import { animate } from 'motion/mini';
import { inView, spring } from 'motion';

const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// How a thing moves says what it is: a marker is quick, a panel has weight, the sun takes its time.
const springs = {
	quick: { visualDuration: 0.22, bounce: 0.2 },
	soft: { visualDuration: 0.32, bounce: 0.28 },
	slow: { visualDuration: 0.9, bounce: 0.25 }
};

/** A small answer to what a person just did. An element moved here has no CSS transition and no GSAP. */
export function play(
	element: Element,
	keyframes: Parameters<typeof animate>[1],
	feel: keyof typeof springs = 'quick',
	delay = 0
) {
	if (still()) return;
	return animate(element, keyframes, { type: spring, ...springs[feel], delay });
}

/** A marker that comes over from the entry that had it: attach it to the marker inside each entry. */
export function glide() {
	let last: DOMRect | undefined;
	return (marker: HTMLElement) => {
		const now = marker.getBoundingClientRect();
		if (last && now.width && last.width)
			play(marker, {
				transform: [
					`translate(${last.left - now.left}px, ${last.top - now.top}px) scale(${last.width / now.width}, ${last.height / now.height})`,
					'translate(0px, 0px) scale(1, 1)'
				]
			});
		last = now;
	};
}

/** Buttons give way under the finger. One listener for the page, so new buttons need nothing. */
export function pressable(root: HTMLElement) {
	const down = (e: PointerEvent) => {
		const button = (e.target as Element).closest<HTMLElement>('button:enabled, .button');
		if (!button) return;
		play(button, { transform: ['scale(1)', 'scale(0.95)'] });
		addEventListener('pointerup', () => play(button, { transform: ['scale(0.95)', 'scale(1)'] }, 'soft'), {
			once: true
		});
	};
	root.addEventListener('pointerdown', down);
	return () => root.removeEventListener('pointerdown', down);
}

/** The children settle into place, one after the other, when they are first scrolled to. They are
 *  never hidden, so nothing is lost if this does not run. */
export function settle(root: HTMLElement) {
	// What is on screen already stays where the visitor saw it.
	if (still() || root.getBoundingClientRect().top < innerHeight) return;
	return inView(root, () => {
		[...root.children].forEach((child, i) =>
			play(child, { transform: ['translateY(28px)', 'translateY(0px)'] }, 'soft', Math.min(i, 7) * 0.04)
		);
	});
}
