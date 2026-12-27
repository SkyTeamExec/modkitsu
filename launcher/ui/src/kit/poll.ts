// In place of web/src/lib/poll.ts, which works around what SvelteKit does when a page cannot be loaded.
import { refreshAll } from './pages.svelte.ts';

export const refresh = refreshAll;
/** For `$effect`: reloads the data of a page every `ms` while it is on screen. */
export function poll(ms: number) {
	const timer = setInterval(() => {
		if (!document.hidden) void refreshAll();
	}, ms);
	return () => clearInterval(timer);
}
