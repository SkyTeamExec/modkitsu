import { onMount } from 'svelte';
import { arrivals, open } from './pages.svelte.ts';

export { refreshAll } from './pages.svelte.ts';
type How = { replaceState?: boolean; reset?: boolean; refreshAll?: boolean };
/** It always loads anew, so there is nothing to do for `refreshAll`. */
export const goto = (to: string | URL, { replaceState, reset }: How = {}) =>
	open(String(to), { replace: replaceState, reset });
type From = { from: { url: URL; route: { id: string | null } } | null };
/** It does not say where one came from: the way back is the launcher's. */
export const afterNavigate = (then: (navigation: From) => void) =>
	onMount(() => {
		const arrived = () => then({ from: null });
		arrived();
		arrivals.add(arrived);
		return () => arrivals.delete(arrived);
	});

/** The quick search closes on the click that chooses; there is nothing else to wait for here. */
export const onNavigate = (_: () => void) => {};
