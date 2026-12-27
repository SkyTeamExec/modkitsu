import { onMount } from 'svelte';
import { arrivals, open } from './pages.svelte.ts';

export { refreshAll } from './pages.svelte.ts';
export const goto = (to: string | URL) => open(String(to));
type From = { from: { url: URL; route: { id: string | null } } | null };
/** It does not say where one came from: the way back is the launcher's. */
export const afterNavigate = (then: (navigation: From) => void) =>
	onMount(() => {
		const arrived = () => then({ from: null });
		arrived();
		arrivals.add(arrived);
		return () => arrivals.delete(arrived);
	});
