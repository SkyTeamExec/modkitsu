import { gsap } from 'gsap';

/** A page comes in block by block. They end as they were, so nothing of this stays on them. */
export function arrive(main: HTMLElement) {
	if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
	// A page is one column of blocks, or a few of them.
	const [first, ...more] = main.children;
	const blocks = first && !more.length && first.children.length ? [...first.children] : [...main.children];
	const coming = gsap.fromTo(
		blocks,
		{ y: 18, opacity: 0 },
		{
			...{ y: 0, opacity: 1, duration: 0.4, ease: 'power3.out', clearProps: 'transform,opacity' },
			stagger: { each: 0.05, amount: Math.min(0.3, blocks.length * 0.05) }
		}
	);
	return () => coming.progress(1).kill();
}
