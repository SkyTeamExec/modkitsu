import { afterEach, expect, mock, spyOn, test } from 'bun:test';

mock.module('$app/env/private', () => ({
	IDENTITY_URL: 'http://identity',
	CATALOG_URL: 'http://catalog',
	SEARCH_URL: 'http://search',
	IMAGES_URL: 'http://images',
	// The example of the imgproxy documentation.
	IMGPROXY_KEY: Buffer.from('943b421c9eb07c830af81030552c86009268de4e532ba2ee2eab8247c6da0881', 'hex'),
	IMGPROXY_SALT: Buffer.from('520f986b998545b4785e0defbc4f3c1203f22de2374a3d53cb7a7fe9fea309c5', 'hex')
}));
const { upstream } = await import('./api.ts');
const { localPath } = await import('./session.ts');
const { picture } = await import('./images.ts');
const { bestVersion } = await import('./projects.ts');
const { actions } = await import('../../routes/signin/+page.server.ts');

afterEach(() => mock.restore());

/** Signs out against services that answer with these statuses, and returns what the action threw. */
async function signOut(cookie: string | undefined, me: number, logout = 204) {
	const calls: string[] = [];
	spyOn(console, 'error').mockImplementation(() => {});
	spyOn(globalThis, 'fetch').mockImplementation((async (request: Request) => {
		const { pathname } = new URL(request.url);
		calls.push(pathname);
		const status = pathname === '/v1/me' ? me : logout;
		if (status === 0) throw new TypeError('connection refused');
		return status === 204 ? new Response(null, { status }) : Response.json({ csrf_token: 'x' }, { status });
	}) as unknown as typeof fetch);
	const event = { cookies: { get: () => cookie, set: () => {} }, getClientAddress: () => '192.0.2.1' };
	const thrown = await actions.signout(event as never).catch((e: unknown) => e);
	return { status: (thrown as { status: number }).status, calls };
}

test('signing out never pretends', async () => {
	expect((await signOut('s', 200)).status).toBe(303);
	expect((await signOut('s', 200)).calls).toContain('/v1/auth/logout');
	// Nothing to end: no cookie, or a session that is already over.
	expect((await signOut(undefined, 0)).status).toBe(303);
	expect((await signOut('s', 401)).status).toBe(303);
	expect((await signOut('s', 200, 401)).status).toBe(303);
	for (const status of [0, 429, 500, 503]) {
		expect((await signOut('s', status)).status).toBe(503);
		expect((await signOut('s', 200, status)).status).toBe(503);
	}
});

test('routes like the gateway', () => {
	expect(upstream('/v1/me')).toBe('http://identity');
	expect(upstream('/v1/me/projects')).toBe('http://catalog');
	expect(upstream('/v1/auth/mfa')).toBe('http://identity');
	expect(upstream('/v1/projects/x/similar')).toBe('http://search');
	expect(upstream('/v1/projects/similar')).toBe('http://catalog');
	expect(upstream('/v1/search')).toBe('http://search');
});

test('only returns to paths of this site', () => {
	expect(localPath('/projects/x?loader=fabric')).toBe('/projects/x?loader=fabric');
	for (const bad of [null, '', 'https://evil.test', '//evil.test', '/\\evil.test', '/a\\b', '/a\nb'])
		expect(localPath(bad)).toBe('/');
});

test('signs image addresses', () => {
	expect(picture('', 'icon')).toBeNull();
	// Computed with Python's hmac module.
	expect(picture('abc', 'icon')?.webp).toBe(
		'http://images/SJM1zvLp1np9lxLqlNQcZgNgjMsM1336gGmB2OVEZgU/rs:fill:96:96/plain/abc@webp'
	);
});

test('offers the newest release that fits', () => {
	const version = (id: string, channel: string, game: string, loader: string, status = 'published') =>
		({ id, channel, status, game_versions: [game], loaders: [loader] }) as never;
	const all = [
		version('draft', 'release', '1.21.4', 'fabric', 'draft'),
		version('beta', 'beta', '1.21.4', 'fabric'),
		version('release', 'release', '1.21.4', 'fabric'),
		version('forge', 'alpha', '1.20.1', 'forge')
	];
	expect(bestVersion(all, '1.21.4', 'fabric')?.id).toBe('release');
	expect(bestVersion(all, '', 'forge')?.id).toBe('forge');
	expect(bestVersion(all, '1.20.1', 'fabric')).toBeUndefined();
});
