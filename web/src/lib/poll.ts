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
		// Nobody came to the page, so it does not count as a view (lib/server/views.ts).
		const headers = new Headers(init?.headers ?? (input instanceof Request ? input.headers : undefined));
		headers.set('x-refresh', '1');
		const response = await real(input, { ...init, headers }).catch(() => null);
		// A failed load arrives inside a 200, as a node of type error.
		if (response?.ok && !(await response.clone().text()).includes('"type":"error"')) return response;
		return new Promise<Response>(() => {});
	};
	window.fetch = patched as typeof fetch;
	return refreshAll();
}

/** For `$effect`: reloads the data of a page every `ms` while it is on screen. */
export function poll(ms: number) {
	// shortcut: asks again even while lib/live.ts hears of changes, let it rest then if these pages become a load
	const timer = setInterval(() => {
		if (!document.hidden) void refresh();
	}, ms);
	return () => clearInterval(timer);
}
