// The server platform, as pages call it from the browser: the gateway has /v1 on
// the same origin, so the session cookie goes along.
import { refreshAll } from '$app/navigation';
import { toast } from '#lib/toast.svelte.ts';

export const TWO_FACTOR =
	'Two-factor authentication is required. Anyone who gets into your account can control your servers and your VPS, so turn it on to protect them.';

export type Answer<T> = { ok: true; data: T } | { ok: false; status: number; detail: string };

/** One call that changes something. A failure is said in a toast. */
export async function send<T = unknown>(
	csrf: string,
	method: 'POST' | 'PUT' | 'PATCH' | 'DELETE',
	path: string,
	body?: object | Blob | string
): Promise<Answer<T>> {
	const raw = body instanceof Blob || typeof body === 'string';
	try {
		const response = await fetch(path, {
			method,
			headers: {
				'x-csrf-token': csrf,
				...(body !== undefined && { 'content-type': raw ? 'application/octet-stream' : 'application/json' })
			},
			body: body === undefined || raw ? body : JSON.stringify(body)
		});
		const text = await response.text();
		const data = text ? JSON.parse(text) : undefined;
		if (response.ok) return { ok: true, data };
		const said: string = data?.detail ?? 'This did not work.';
		const detail = said[0]!.toUpperCase() + said.slice(1).replace(/\.?$/, '.');
		toast(detail);
		return { ok: false, status: response.status, detail };
	} catch {
		const detail = 'This is not working right now. Try again soon.';
		toast(detail);
		return { ok: false, status: 0, detail };
	}
}

/** send, then loads again what the page shows. */
export async function change(...call: Parameters<typeof send>): Promise<boolean> {
	const answer = await send(...call);
	if (answer.ok) await refreshAll();
	return answer.ok;
}

/** For `{@attach}`: loads again every few seconds while the page is in view. */
export const watch = (seconds: number) => () => {
	const timer = setInterval(() => {
		if (document.visibilityState === 'visible') void refreshAll();
	}, seconds * 1000);
	return () => clearInterval(timer);
};

export const size = (bytes: number) => {
	const units = ['B', 'KB', 'MB', 'GB'];
	const at = bytes < 1 ? 0 : Math.min(Math.floor(Math.log2(bytes) / 10), units.length - 1);
	return `${(bytes / 1024 ** at).toFixed(at && 1)} ${units[at]}`;
};
