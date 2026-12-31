/**
 * For `{@attach}`: says whether a picture came, also if it was there before the scripts were. Svelte
 * catches those with an attribute, which the content security policy refuses.
 */
export const loaded =
	(came?: (img: HTMLImageElement) => void, failed?: () => void) => (img: HTMLImageElement) => {
		const say = () => (img.naturalWidth ? came?.(img) : failed?.());
		if (img.complete) return say();
		img.addEventListener('load', say);
		img.addEventListener('error', say);
	};
