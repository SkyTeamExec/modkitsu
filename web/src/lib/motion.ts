import { animate } from 'motion/mini';
import { inView } from 'motion';

const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

// Small answers to what a person just did. An element moved here has no CSS transition and no GSAP.
export function play(element: Element, keyframes: Parameters<typeof animate>[1], duration = 0.2, delay = 0) {
	if (still()) return;
	animate(element, keyframes, { duration, delay, ease: 'easeOut' });
}

/** A marker that comes over from the entry that had it: attach it to the marker inside each entry. */
export function glide() {
	let last: DOMRect | undefined;
	return (marker: HTMLElement) => {
		const now = marker.getBoundingClientRect();
		if (last && now.width)
			play(marker, {
				transform: [
					`translateX(${last.left - now.left}px) scaleX(${last.width / now.width})`,
					'translateX(0px) scaleX(1)'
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
		play(button, { transform: ['scale(1)', 'scale(0.96)'] }, 0.15);
		addEventListener('pointerup', () => play(button, { transform: ['scale(0.96)', 'scale(1)'] }), {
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
			play(child, { transform: ['translateY(28px)', 'translateY(0px)'] }, 0.25, Math.min(i, 7) * 0.04)
		);
	});
}
