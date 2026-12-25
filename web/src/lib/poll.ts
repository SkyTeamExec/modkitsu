import { refreshAll } from '$app/navigation';

/**
 * Reloads the page's data. When that fails, SvelteKit would swap the page for the error page, so
 * its data request is left unanswered instead: the old data stays and the next call tries again.
 */
export function refresh() {
	const real = window.fetch;
	const patched = async (input: RequestInfo | URL, init?: RequestInit) => {
		if (!String(input instanceof Request ? input.url : input).includes('/__data.json'))
			return real(input, init);
		window.fetch = real;
		const response = await real(input, init).catch(() => null);
		// A failed load arrives inside a 200, as a node of type error.
		if (response?.ok && !(await response.clone().text()).includes('"type":"error"')) return response;
		return new Promise<Response>(() => {});
	};
	window.fetch = patched as typeof fetch;
	return refreshAll();
}

/** For `$effect`: reloads the data of a page every `ms` while it is on screen. */
export function poll(ms: number) {
	// ponytail: polling, not server-sent events; change when many people keep these pages open
	const timer = setInterval(() => {
		if (!document.hidden) void refresh();
	}, ms);
	return () => clearInterval(timer);
}
