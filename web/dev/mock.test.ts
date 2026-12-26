import { beforeEach, expect, test } from 'bun:test';
import { Glob } from 'bun';
import { handle, reset, routes } from './mock.ts';

const site = 'http://mock';
beforeEach(() => reset());

/** Asks as one of the sample accounts. */
async function as(user: string, method: string, path: string, body?: unknown) {
	const response = await handle(
		new Request(site + path, {
			method,
			headers: user ? { cookie: `__Host-session=${user}` } : {},
			body: body === undefined ? undefined : JSON.stringify(body)
		})
	);
	const text = await response.text();
	return { status: response.status, headers: response.headers, body: text && JSON.parse(text) };
}
const find = async (user: string, slug: string) => (await as(user, 'GET', `/v1/projects/${slug}`)).body;

test('every call of the web app has an answer', async () => {
	const calls = new Set<string>();
	for await (const file of new Glob('src/**/*.{ts,svelte}').scan())
		if (!file.includes('.test.'))
			for (const [, method, path] of (await Bun.file(file).text()).matchAll(
				/\.(GET|POST|PUT|PATCH|DELETE)\(\s*'(\/v1\/[^']+)'/g
			))
				calls.add(`${method} ${path}`);
	expect(calls.size).toBeGreaterThan(50);
	expect([...calls].filter((call) => !(call in routes))).toEqual([]);
});

test('signing in offers each role and only leads to this site', async () => {
	const page = await (await handle(new Request(`${site}/v1/auth/github/start?redirect=%2Fdashboard`))).text();
	for (const user of ['kitsune', 'player', 'momiji', 'tanuki']) expect(page).toContain(`as=${user}`);
	const go = (to: string) =>
		handle(new Request(`${site}/v1/auth/sample?as=tanuki&redirect=${encodeURIComponent(to)}`));
	const inside = await go('/moderation');
	expect(inside.headers.get('location')).toBe('/moderation');
	expect(inside.headers.get('set-cookie')).toStartWith('__Host-session=tanuki;');
	expect((await go('//evil.example')).headers.get('location')).toBe('/');
	expect((await as('tanuki', 'GET', '/v1/me')).body).toMatchObject({ role: 'admin', mfa_passed: true });
	expect((await as('', 'GET', '/v1/me')).status).toBe(401);
});

test('a change shows until the data is reset', async () => {
	const project = {
		slug: 'my-first-mod',
		type: 'mod',
		title: 'My first mod',
		summary: 'x',
		license: 'MIT',
		body_md: ''
	};
	expect((await as('kitsune', 'POST', '/v1/projects', project)).status).toBe(200);
	expect((await as('kitsune', 'POST', '/v1/projects', project)).body.code).toBe('slug_taken');
	expect((await find('kitsune', 'my-first-mod')).member_role).toBe('owner');
	expect((await as('', 'GET', '/v1/projects/my-first-mod')).status).toBe(404);
	reset();
	expect((await as('kitsune', 'GET', '/v1/projects/my-first-mod')).status).toBe(404);
});

test('an uploaded version goes through scan and review to a download', async () => {
	const { id } = await find('kitsune', 'deep-dread');
	const made = await as('kitsune', 'POST', `/v1/projects/${id}/versions`, {
		...{ version_number: '9.0.0', channel: 'release', side: 'both', changelog_md: '' },
		...{ loaders: ['fabric'], game_versions: ['1.21.4'], dependencies: [] }
	});
	const version = made.body.id;
	const begun = await as('kitsune', 'POST', `/v1/versions/${version}/uploads`, {
		filename: 'a.jar',
		size_bytes: 3
	});
	await handle(new Request(begun.body.url, { method: 'PUT', body: 'abc' }));
	expect((await as('kitsune', 'POST', `/v1/uploads/${begun.body.id}/complete`)).body.sha512).toHaveLength(
		128
	);
	expect((await as('kitsune', 'POST', `/v1/versions/${version}/submit`)).body.status).toBe('scanning');
	await Bun.sleep(30);
	const queue = (await as('momiji', 'GET', '/v1/moderation/queue')).body.items;
	const item = queue.find((i: { version_id: string }) => i.version_id === version);
	expect((await as('kitsune', 'GET', '/v1/moderation/queue')).status).toBe(403);
	await as('momiji', 'POST', `/v1/moderation/items/${item.id}/decision`, {
		decision: 'approve',
		reason: 'ok'
	});
	const file = await handle(new Request(`${site}/v1/versions/${version}/download`));
	expect(await file.text()).toBe('abc');
	expect((await as('kitsune', 'GET', '/v1/me/notifications')).body.items[0].message).toContain('9.0.0');
});

test('pictures come for sample and uploaded hashes', async () => {
	const { icon } = await find('', 'deep-dread');
	const picture = await handle(new Request(`${site}/signature/rs:fill:96:96/plain/${icon}@avif`));
	expect(picture.headers.get('content-type')).toBe('image/svg+xml');
});
