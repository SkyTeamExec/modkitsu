// The server platform, as pages call it from the browser: the gateway has /v1 on
// the same origin, so the session cookie goes along.
import { loaderName } from './tags.ts';
import { refreshAll } from '$app/navigation';
import { country } from '#lib/payouts.ts';
import { held, live } from '#lib/live.ts';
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

/** The id behind a user name, or nothing, which is said in a toast. */
export async function userOf(name: FormDataEntryValue | null): Promise<string | undefined> {
	const found = await fetch(`/v1/users/${encodeURIComponent(String(name).trim())}`).catch(() => undefined);
	if (found?.ok) return (await found.json()).id;
	toast(
		found?.status === 404
			? 'There is nobody with this user name.'
			: 'This is not working right now. Try again soon.'
	);
}

/** "Paper 1.21.4". The lists of projects call what a vanilla server runs "No loader". */
export const software = (s: { loader: string; game_version: string }) =>
	`${s.loader === 'vanilla' ? 'Vanilla' : loaderName(s.loader)} ${s.game_version}`;

export const dollars = (cents: number) =>
	new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD' }).format(cents / 100);

export const STATUS_FILTER = {
	name: 'status',
	label: 'Status',
	options: [
		{ value: '', label: 'Any status' },
		{ value: 'running', label: 'Running' },
		{ value: 'installing,starting,stopping', label: 'Changing' },
		{ value: 'stopped', label: 'Stopped' },
		{ value: 'crashed,failed', label: 'In trouble' },
		{ value: 'offline', label: 'Node is away' }
	]
};
export const ONLINE_FILTER = {
	name: 'online',
	label: 'Connection',
	options: [
		{ value: '', label: 'Online or not' },
		{ value: 'true', label: 'Online' },
		{ value: 'false', label: 'Offline' }
	]
};

/** 100 is one core. */
export const cores = (percent: number) => `${percent / 100} ${percent === 100 ? 'core' : 'cores'}`;

/** Goes to a page of another site. As a link, which the launcher opens in the browser. */
export function leaveFor(url: string) {
	const link = Object.assign(document.createElement('a'), { href: url });
	document.body.append(link);
	link.click();
	link.remove();
}

/** Opens the page of the server in the launcher. A browser does not say whether there is one, but then
 * it asks or gives way, and this page is not in front any more. Without one, `missing` is next. */
export function inLauncher(code: string, missing: () => void, what: 'server' | 'world' = 'server') {
	const given = new AbortController();
	const { signal } = given;
	addEventListener('blur', () => given.abort(), { signal });
	document.addEventListener('visibilitychange', () => given.abort(), { signal });
	const timer = setTimeout(() => {
		given.abort();
		missing();
	}, 2500);
	signal.addEventListener('abort', () => clearTimeout(timer));
	leaveFor(`modkitsu://${what}/${code}`);
}

/**
 * For `{@attach}`: loads again every few seconds while the page is in view. Once a minute is enough
 * while changes are heard of as they happen.
 */
export const watch = (seconds: number) => () => {
	let last = Date.now();
	const timer = setInterval(() => {
		if (document.visibilityState !== 'visible' || held() || (live() && Date.now() - last < 60_000)) return;
		last = Date.now();
		void refreshAll();
	}, seconds * 1000);
	return () => clearInterval(timer);
};

/** Where a relay is, from its two letters. */
export const whereabouts = (code: string) => (code ? country(code) : 'Country not known yet');

/** A round trip. 0 stands for one that was not measured. */
export const millis = (ms: number) =>
	ms ? `${ms < 10 ? ms.toFixed(1) : Math.round(ms)} ms` : 'Not measured yet';

export const size = (bytes: number) => {
	const units = ['B', 'KB', 'MB', 'GB', 'TB'];
	const at = bytes < 1 ? 0 : Math.min(Math.floor(Math.log2(bytes) / 10), units.length - 1);
	return `${(bytes / 1024 ** at).toFixed(at && 1)} ${units[at]}`;
};
