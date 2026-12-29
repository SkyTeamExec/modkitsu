import { afterEach, expect, mock, test } from 'bun:test';

let toasts: string[] = [];
const loads = { now: 0 };
mock.module('#lib/loads.svelte.ts', () => ({ loads }));
mock.module('#lib/toast.svelte.ts', () => ({ toast: (text: string) => toasts.push(text) }));
mock.module('$app/forms', () => ({ deserialize: JSON.parse }));
let refreshed = async () => {};
mock.module('$app/navigation', () => ({ refreshAll: () => refreshed() }));
const { submit } = await import('./form.ts');
const { upload } = await import('./upload.ts');
const { refresh } = await import('./poll.ts');
const { versionSays } = await import('./content.ts');

const realFetch = globalThis.fetch;
afterEach(() => {
	globalThis.fetch = realFetch;
	toasts = [];
});

test('an ended session keeps what was typed', async () => {
	let updated = 0;
	const form = { ariaBusy: null, querySelector: () => null };
	const after = await submit('Saved')({ formElement: form, cancel: () => {} } as never);
	expect(loads.now).toBe(1);
	await after!({
		result: { type: 'redirect', status: 303, location: '/signin?return=%2F' },
		update: async () => void updated++
	} as never);
	expect(loads.now).toBe(0);
	expect(updated).toBe(0);
	expect(toasts).toEqual(['Session ended; sign in in another tab, then send again']);
});

test('a slow check is retried without sending the file again', async () => {
	let puts = 0;
	globalThis.XMLHttpRequest = class {
		upload = {};
		status = 200;
		onload = () => {};
		open() {}
		setRequestHeader() {}
		send() {
			puts++;
			queueMicrotask(() => this.onload());
		}
	} as never;
	const calls: string[] = [];
	const answers = [
		'{"type":"success","data":{"id":"u1","url":"http://s3"}}',
		'upstream request timeout', // the gateway's 504 is not JSON
		'{"type":"failure","data":{"problem":{"status":503,"detail":"This is not working right now."}}}',
		'{"type":"success","data":{"sha512":"abc"}}'
	];
	globalThis.fetch = (async (url: string) => {
		calls.push(url);
		return new Response(answers.shift());
	}) as never;
	const file = new File(['x'], 'mod.jar');
	const send = () => upload(file, {}, () => {});
	await expect(send()).rejects.toThrow('not sent twice');
	await expect(send()).rejects.toThrow('This is not working right now.');
	expect(await send()).toBe('abc');
	expect(puts).toBe(1);
	expect(calls).toEqual(['?/begin', '?/complete', '?/complete', '?/complete']);
});

test('a failed refresh leaves the page alone', async () => {
	const data = () => fetch('http://web/x/__data.json');
	let got: Response | undefined;
	refreshed = async () => void (got = await data());
	const settles = () => Promise.race([refresh().then(() => true), Bun.sleep(20).then(() => false)]);
	const failures = [
		() => Promise.reject(new TypeError('offline')),
		async () => new Response('bad gateway', { status: 502 }),
		async () => new Response('{"type":"data","nodes":[{"type":"error","error":{},"status":503}]}')
	];
	globalThis.fetch = ((url: string) => window.fetch(url)) as never;
	for (const failure of failures) {
		const patched = (async () => failure()) as never;
		globalThis.window = { fetch: patched } as never;
		expect(await settles()).toBe(false);
		expect(window.fetch).toBe(patched);
	}
	globalThis.window = { fetch: (async () => new Response('{"type":"data","nodes":[]}')) as never } as never;
	expect(await settles()).toBe(true);
	expect(await got!.text()).toContain('nodes');
});

test('a version page says what fits the viewer', () => {
	const says = (status: string, more: Partial<Parameters<typeof versionSays>[0]> = {}) =>
		versionSays({ status, visibility: 'public', approved: true, role: 'owner', ...more });
	expect(says('draft')).toContain('submit');
	expect(says('draft', { role: 'viewer' })).not.toContain('Add the file');
	expect(says('published')).toContain('can be downloaded');
	expect(says('published', { visibility: 'draft' })).toContain('once the project is public');
	expect(says('published', { visibility: 'draft', role: 'uploader' })).toContain('maintainer');
	expect(says('published', { visibility: 'hidden' })).toContain('hidden');
	expect(says('in_review')).toContain('found something');
	expect(says('in_review', { approved: false })).toContain('reviews the project');
	expect(says('rejected', { role: 'viewer' })).not.toContain('below');
	for (const status of ['scanning', 'in_review']) {
		const text = says(status, { decision: 'rejected' });
		expect(text).toContain('not published');
		expect(text).not.toContain('being scanned');
	}
});
