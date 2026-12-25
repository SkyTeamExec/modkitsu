import { refreshAll } from '$app/navigation';

/** For `$effect`: reloads the data of a page every `ms` while it is on screen. */
export function poll(ms: number) {
	// ponytail: polling, not server-sent events; change when many people keep these pages open
	const timer = setInterval(() => {
		if (!document.hidden) void refreshAll();
	}, ms);
	return () => clearInterval(timer);
}
