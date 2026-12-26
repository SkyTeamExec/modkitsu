import { play } from '#lib/motion.ts';

/** Where an element is when it is not pressed in: that makes it smaller for a moment. */
function resting(anchor: Element) {
	const now = anchor.getBoundingClientRect();
	if (!(anchor instanceof HTMLElement)) return now;
	const { offsetWidth: w, offsetHeight: h } = anchor;
	return new DOMRect(now.left + (now.width - w) / 2, now.top + (now.height - h) / 2, w, h);
}

/** Puts an open popover beside `anchor`: below it, or above where there is more room. */
export function place(
	popup: HTMLElement,
	anchor: Element | { x: number; y: number },
	{ stretch = false, end = false, middle = false } = {}
) {
	const box = anchor instanceof Element ? resting(anchor) : new DOMRect(anchor.x, anchor.y, 0, 0);
	const gap = 6;
	const { style } = popup;
	style.maxHeight = '';
	if (stretch) style.minWidth = `${box.width}px`;
	const below = innerHeight - box.bottom - 2 * gap;
	const above = box.top - 2 * gap;
	const up = popup.offsetHeight > below && above > below;
	style.maxHeight = `${up ? above : below}px`;
	const left = middle
		? box.left + (box.width - popup.offsetWidth) / 2
		: end
			? box.right - popup.offsetWidth
			: box.left;
	style.left = `${Math.max(gap, Math.min(left, document.documentElement.clientWidth - popup.offsetWidth - gap))}px`;
	style.top = `${up ? box.top - gap - popup.offsetHeight : box.bottom + gap}px`;
	style.transformOrigin = `${middle ? 'center' : end ? 'right' : 'left'} ${up ? 'bottom' : 'top'}`;
	return up;
}

/** `place`, and it grows out of what it belongs to. */
export function appear(...args: Parameters<typeof place>) {
	const from = place(...args) ? '6px' : '-6px';
	play(
		args[0],
		{ opacity: [0, 1], transform: [`translateY(${from}) scale(0.96)`, 'translateY(0px) scale(1)'] },
		'soft'
	);
}

/** For the `ontoggle` of a menu that opens from its button. */
export const menu = (e: ToggleEvent & { currentTarget: HTMLElement }) => {
	const popup = e.currentTarget;
	const button = document.querySelector(`[popovertarget="${popup.id}"]`);
	if (e.newState === 'open' && button) appear(popup, button, { end: true });
};
