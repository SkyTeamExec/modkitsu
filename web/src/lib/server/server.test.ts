import type { Version } from './api.ts';
import { afterEach, expect, mock, spyOn, test } from 'bun:test';

mock.module('$app/env/private', () => ({
	IDENTITY_URL: 'http://identity',
	CATALOG_URL: 'http://catalog',
	SEARCH_URL: 'http://search',
	FILE_URL: 'http://file',
	MODERATION_URL: 'http://moderation',
	COMMUNITY_URL: 'http://community',
	NOTIFICATION_URL: 'http://notification',
	ANALYTICS_URL: 'http://analytics',
	REVENUE_URL: 'http://revenue',
	FLEET_URL: 'http://fleet',
	INGEST_TOKEN: 'shared-with-analytics',
	IMAGES_URL: 'http://images',
	// The example of the imgproxy documentation.
	IMGPROXY_KEY: Buffer.from('943b421c9eb07c830af81030552c86009268de4e532ba2ee2eab8247c6da0881', 'hex'),
	IMGPROXY_SALT: Buffer.from('520f986b998545b4785e0defbc4f3c1203f22de2374a3d53cb7a7fe9fea309c5', 'hex')
}));
mock.module('$app/state', () => ({ page: {} }));
const { attempt, upstream } = await import('./api.ts');
const { destination, localPath, me, signedIn, staff } = await import('./session.ts');
const { outside, picture } = await import('./images.ts');
const { bestVersion } = await import('#lib/content.ts');
const { offers, runsOn } = await import('./projects.ts');
const { actions } = await import('../../routes/signin/+page.server.ts');
const { people, named } = await import('./names.ts');
const { recordView } = await import('./views.ts');
const { forgetTags, tags } = await import('./tags.ts');
const { admin } = await import('./session.ts');
const { read, sets } = await import('./search.ts');
const { load: review } = await import('../../routes/moderation/items/[id]/+page.server.ts');

afterEach(() => mock.restore());

/** Signs out against services that answer with these statuses, and returns what the action threw. */
async function signOut(cookie: string | undefined, me: number, logout = 204, next = '') {
	const calls: string[] = [];
	spyOn(console, 'error').mockImplementation(() => {});
	spyOn(globalThis, 'fetch').mockImplementation((async (request: Request) => {
		const { pathname } = new URL(request.url);
		calls.push(pathname);
		const status = pathname === '/v1/me' ? me : logout;
		if (status === 0) throw new TypeError('connection refused');
		return status === 204 ? new Response(null, { status }) : Response.json({ csrf_token: 'x' }, { status });
	}) as unknown as typeof fetch);
	const event = {
		url: new URL(`http://localhost/signin?${new URLSearchParams(next ? { next } : {})}`),
		cookies: { get: () => cookie, set: () => {} },
		getClientAddress: () => '192.0.2.1'
	};
	const thrown = await actions.signout(event as never).catch((e: unknown) => e);
	const { status, location } = thrown as { status: number; location?: string };
	return { status, location, calls };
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

test('signing out for another account leads back, and only to this site', async () => {
	const to = async (next: string) => (await signOut('s', 200, 204, next)).location;
	expect(await to('')).toBe('/');
	expect(await to('/launcher/connect?port=1')).toBe('/signin?next=%2Flauncher%2Fconnect%3Fport%3D1');
	expect(await to('https://example.com/x')).toBe('/signin?next=%2F');
});

test('sends every path of the API where the gateway sends it', async () => {
	const read = (path: string) => Bun.file(`${import.meta.dir}/../../../../${path}`).text();
	const routes = [
		...(await read('deploy/dev/envoy.yaml')).matchAll(
			/match: \{(safe_regex: \{regex: "(.+)"\}|(path|path_separated_prefix): (\S+))\}\r?\n\s+route: \{cluster: (\w+)/g
		)
	].map(([, , regex, kind, path, cluster]) => ({
		cluster,
		takes: regex
			? (p: string) => new RegExp(`^(${regex})$`).test(p)
			: (p: string) => p === path || (kind === 'path_separated_prefix' && p.startsWith(`${path}/`))
	}));
	// Agents, relays and the counter of views have their own ways in: no page asks for those.
	const paths = [...(await read('api/openapi.yaml')).matchAll(/^ {2}(\/v1\/\S+):\s*$/gm)]
		.map((m) => m[1].replace(/\{\w+\}/g, 'x'))
		.filter((path) => !/^\/v1\/(agent|relay|views)(\/|$)/.test(path));
	expect(paths.length).toBeGreaterThan(100);
	const wrong = paths.flatMap((path) => {
		const cluster = routes.find((r) => r.takes(path))?.cluster;
		// Pages never open the live connection through this server.
		return cluster === 'realtime' || upstream(path) === `http://${cluster}`
			? []
			: [`${path}: ${upstream(path)}, not ${cluster}`];
	});
	expect(wrong).toEqual([]);
});

test('routes like the gateway', () => {
	expect(upstream('/v1/me')).toBe('http://identity');
	for (const path of [
		'nodes',
		'servers/x/snapshots',
		'loaders',
		'plans',
		'me/plan',
		'me/subscription',
		'me/invoices/x/pay',
		'worlds/x/join'
	])
		expect(upstream(`/v1/${path}`)).toBe('http://fleet');
	expect(upstream('/v1/me/projects')).toBe('http://catalog');
	expect(upstream('/v1/me/modrinth/projects')).toBe('http://catalog');
	expect(upstream('/v1/auth/mfa')).toBe('http://identity');
	expect(upstream('/v1/projects/x/similar')).toBe('http://search');
	expect(upstream('/v1/projects/similar')).toBe('http://catalog');
	expect(upstream('/v1/search')).toBe('http://search');
	expect(upstream('/v1/versions/x/uploads')).toBe('http://file');
	expect(upstream('/v1/projects/x/uploads')).toBe('http://file');
	expect(upstream('/v1/uploads/x/complete')).toBe('http://file');
	expect(upstream('/v1/projects/uploads')).toBe('http://catalog');
	expect(upstream('/v1/versions/x/submit')).toBe('http://catalog');
	expect(upstream('/v1/versions/x/test-download')).toBe('http://file');
	expect(upstream('/v1/versions/x/download')).toBe('http://catalog');
	expect(upstream('/v1/moderation/queue')).toBe('http://moderation');
	expect(upstream('/v1/reports')).toBe('http://moderation');
	expect(upstream('/v1/users/x')).toBe('http://identity');
	expect(upstream('/v1/me/invitations')).toBe('http://catalog');
	expect(upstream('/v1/me/organizations')).toBe('http://catalog');
	expect(upstream('/v1/organizations/x')).toBe('http://catalog');
	expect(upstream('/v1/organizations/x/uploads')).toBe('http://file');
	expect(upstream('/v1/me/follows')).toBe('http://community');
	expect(upstream('/v1/me/logs')).toBe('http://community');
	expect(upstream('/v1/shared-instances/x')).toBe('http://community');
	expect(upstream('/v1/me/shared-instances')).toBe('http://community');
	expect(upstream('/v1/me/friends/x')).toBe('http://community');
	expect(upstream('/v1/me/presence')).toBe('http://community');
	expect(upstream('/v1/me/webhook')).toBe('http://fleet');
	expect(upstream('/v1/logs/x')).toBe('http://community');
	expect(upstream('/v1/projects/x/follow')).toBe('http://community');
	expect(upstream('/v1/projects/x/comments')).toBe('http://community');
	expect(upstream('/v1/followers')).toBe('http://community');
	expect(upstream('/v1/collections')).toBe('http://community');
	expect(upstream('/v1/collections/x/projects/y')).toBe('http://community');
	expect(upstream('/v1/comments/x')).toBe('http://community');
	expect(upstream('/v1/me/notifications/read')).toBe('http://notification');
	expect(upstream('/v1/me/notification-preferences')).toBe('http://notification');
	expect(upstream('/v1/projects/x/stats')).toBe('http://analytics');
	expect(upstream('/v1/me/revenue')).toBe('http://revenue');
	expect(upstream('/v1/me/payouts')).toBe('http://revenue');
	expect(upstream('/v1/admin/revenue/rates')).toBe('http://revenue');
});

test('the lists people choose from are kept, in order, and outlive an outage', async () => {
	const tag = (kind: string, id: string, position = 0) => ({ kind, id, position });
	let items = [
		tag('loader', 'fabric'),
		...['1.20.1', '1.21', '1.9', '26.1'].map((v) => tag('game_version', v))
	];
	let up = true;
	const asked = spyOn(globalThis, 'fetch').mockImplementation((async () => {
		if (!up) throw new TypeError('connection refused');
		return Response.json({ items });
	}) as unknown as typeof fetch);
	spyOn(console, 'error').mockImplementation(() => {});
	const event = { cookies: { get: () => undefined }, getClientAddress: () => '192.0.2.1' } as never;
	const versions = async () => (await tags(event, 'game_version')).map(({ id }) => id);
	forgetTags();
	expect(await versions()).toEqual(['26.1', '1.21', '1.20.1', '1.9']);
	expect((await tags(event, 'loader')).map(({ id }) => id)).toEqual(['fabric']);
	expect(asked).toHaveBeenCalledTimes(1);
	// An administrator's order comes first.
	items = [tag('game_version', '26.1', 5), tag('game_version', '1.8')];
	forgetTags();
	expect(await versions()).toEqual(['1.8', '26.1']);
	up = false;
	forgetTags();
	expect(await versions()).toEqual(['1.8', '26.1']);
	expect(await versions()).toEqual(['1.8', '26.1']);
	expect(asked).toHaveBeenCalledTimes(3);
});

test('only returns to paths of this site', () => {
	expect(localPath('/projects/x?loader=fabric')).toBe('/projects/x?loader=fabric');
	for (const bad of [null, '', 'https://evil.test', '//evil.test', '/\\evil.test', '/a\\b', '/a\nb'])
		expect(localPath(bad)).toBe('/');
	// The form helper takes a redirect to /signin for an ended session, so the step itself is no goal.
	expect(destination('/signin/2fa?next=%2Fcharts')).toBe('/charts');
	expect(destination('/signin/2fa?next=%2F%2Fevil.example')).toBe('/');
	expect(destination('/projects/x?loader=fabric')).toBe('/projects/x?loader=fabric');
	expect(destination(null)).toBe('/');
});

test('signs image addresses', () => {
	expect(picture('', 'icon')).toBeNull();
	// Computed with Python's hmac module.
	expect(picture('abc', 'icon')?.webp).toBe(
		'http://images/u08gMCn9D4dfkhB-LqOZ1h82DrPo7Sg91CYudTmAC_I/rs:fill:96:96/plain/own:abc@webp'
	);
	expect(outside('https://example.com/a?b.png')).toBe(
		'http://images/xRPJISBROVipD7NhZl2mbscyWGODNvPLfmva65Km83E/rs:fit:1600:0/aHR0cHM6Ly9leGFtcGxlLmNvbS9hP2IucG5n'
	);
	expect(outside(`https://example.com/${'a'.repeat(2000)}`)).toBeNull();
});

test('offers the newest release that fits', () => {
	const version = (id: string, channel: string, game: string, loader: string, status = 'published') =>
		({ id, channel, status, game_versions: [game], loaders: [loader] }) as unknown as Version;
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

test('the download dialog gets few versions and still offers the same ones', () => {
	const version = (n: number, channel: string, games: string, loaders: string) => ({
		...{ id: `v${n}`, version_number: `${n}`, channel, status: 'published', side: 'both' },
		...{ game_versions: games.split(' '), loaders: loaders.split(' ') },
		files: [
			{ sha512: 'extra', filename: 'sources.jar', size_bytes: 1, is_primary: false },
			{ sha512: `sha${n}`, filename: `${n}.jar`, size_bytes: 2, is_primary: true }
		],
		dependencies: [
			{ kind: 'required', project_slug: 'lib', project_title: 'Lib' },
			{ kind: 'optional', project_slug: 'map', project_title: 'Map' }
		]
	});
	const all = [
		version(5, 'beta', '1.21.4 1.21', 'fabric'),
		version(4, 'release', '1.21', 'fabric quilt'),
		version(3, 'release', '1.21', 'fabric'),
		version(2, 'release', '1.20.1', 'forge fabric'),
		version(1, 'release', '1.20.1', 'forge')
	] as never[];
	const few = offers(all);
	expect(few.map((o) => o.id)).toEqual(['v5', 'v4', 'v2']);
	expect(few[1]).toMatchObject({
		file: { sha512: 'sha4', filename: '4.jar' },
		needs: [{ project_slug: 'lib', project_title: 'Lib' }]
	});
	for (const game of ['1.21.4', '1.21', '1.20.1'])
		for (const loader of ['fabric', 'quilt', 'forge'])
			expect(bestVersion(few, game, loader)?.id).toBe(bestVersion(all, game, loader)?.['id']);
	expect(offers([])).toEqual([]);
});

/** What a guard does for a visitor whom identity answers like this. */
async function guard(
	check: typeof signedIn,
	status: number,
	body: object = {},
	cookie: string | undefined = 's'
) {
	spyOn(console, 'error').mockImplementation(() => {});
	spyOn(globalThis, 'fetch').mockImplementation((async () => {
		if (status === 0) throw new TypeError('connection refused');
		return Response.json(body, { status });
	}) as unknown as typeof fetch);
	const event = {
		cookies: { get: () => cookie || undefined },
		getClientAddress: () => '192.0.2.1',
		locals: {},
		request: new Request('http://site/dashboard?a=1'),
		url: new URL('http://site/dashboard?a=1')
	};
	return check(event as never).catch((e: { status: number; location?: string }) => e.location ?? e.status);
}

test('pages for signed-in people', async () => {
	const person = { id: 'x', username: 'ann', role: 'user', csrf_token: 'c', mfa_passed: false };
	expect(await guard(signedIn, 200, person)).toMatchObject({
		username: 'ann',
		csrf: { 'X-CSRF-Token': 'c' }
	});
	expect(await guard(signedIn, 200, person, '')).toBe('/signin?next=%2Fdashboard%3Fa%3D1');
	expect(await guard(signedIn, 401)).toBe('/signin?next=%2Fdashboard%3Fa%3D1');
	expect(await guard(signedIn, 200, { mfa_required: true, csrf_token: 'c' })).toBe(
		'/signin/2fa?next=%2Fdashboard%3Fa%3D1'
	);
	// An outage is not a reason to sign in again.
	expect(await guard(signedIn, 0)).toBe(503);
	expect(await guard(signedIn, 500)).toBe(503);
});

test('moderation is for staff with two-factor', async () => {
	const person = { id: 'x', username: 'ann', csrf_token: 'c' };
	for (const role of ['user', 'creator'])
		expect(await guard(staff, 200, { ...person, role, mfa_passed: true })).toBe(404);
	for (const role of ['moderator', 'admin']) {
		expect(await guard(staff, 200, { ...person, role, mfa_passed: false })).toBe('/settings/security');
		expect(await guard(staff, 200, { ...person, role, mfa_passed: true })).toMatchObject({ role });
	}
});

test('failed changes say what to do', async () => {
	spyOn(console, 'error').mockImplementation(() => {});
	const answer = (status: number, error?: object) =>
		attempt(Promise.resolve({ error, response: new Response('', { status }) }));
	expect(await answer(200)).toEqual({ data: undefined });
	expect((await answer(409, { code: 'not_open', detail: 'this item is decided' })).problem).toEqual({
		status: 409,
		code: 'not_open',
		detail: 'This item is decided.'
	});
	expect((await answer(429, { code: 'rate_limited', detail: 'x' })).problem?.detail).toStartWith(
		'Too many requests'
	);
	// What went wrong inside is not for the visitor.
	expect((await answer(500, { code: 'internal', detail: 'pq: secret' })).problem?.detail).not.toContain(
		'secret'
	);
	expect((await attempt(Promise.reject(new Error('down')))).problem?.status).toBe(503);
});

test('a page asks once who is there, a form asks again', async () => {
	const fetched = spyOn(globalThis, 'fetch').mockImplementation((async () =>
		Response.json({ id: 'x', role: 'user' })) as unknown as typeof fetch);
	for (const [method, times] of [
		['GET', 1],
		['POST', 2]
	] as const) {
		fetched.mockClear();
		const event = {
			cookies: { get: () => 's' },
			getClientAddress: () => '192.0.2.1',
			locals: {},
			request: new Request('http://site/', { method }),
			url: new URL('http://site/')
		} as never;
		await me(event);
		await signedIn(event);
		expect(fetched).toHaveBeenCalledTimes(times);
	}
});

/** Answers each path with the given status or body. */
function serve(answers: Record<string, number | object>) {
	spyOn(console, 'error').mockImplementation(() => {});
	spyOn(globalThis, 'fetch').mockImplementation((async (request: Request) => {
		const answer = answers[new URL(request.url).pathname] ?? 404;
		return typeof answer === 'number' ? Response.json({}, { status: answer }) : Response.json(answer);
	}) as unknown as typeof fetch);
}
const visitor = { cookies: { get: () => 's', set: () => {} }, getClientAddress: () => '192.0.2.1' };

test('says deleted only for what is gone', async () => {
	serve({ '/v1/users/a': { username: 'ann' }, '/v1/users/c': 503 });
	const found = await people(visitor as never, ['a', 'b', 'c', null]);
	const name = (id: string | null) => named(found, id, (u) => u.username, 'Deleted account');
	expect(['a', 'b', 'c', null].map(name)).toEqual([
		'ann',
		'Deleted account',
		'Could not load',
		'Deleted account'
	]);
});

test('nothing is approved that could not be read', async () => {
	const item = {
		id: 'i',
		kind: 'version',
		project_id: 'p',
		version_id: 'v',
		files: [],
		others: [],
		submitted_by: null
	};
	const project = {
		id: 'p',
		slug: 'p',
		title: 'P',
		summary: '',
		body_md: '',
		categories: [],
		disclosures: [],
		gallery: []
	};
	const version = { id: 'v', changelog_md: '' };
	const event = {
		...visitor,
		url: new URL('http://web/'),
		request: { method: 'GET' },
		params: { id: 'i' },
		locals: {},
		parent: async () => ({})
	};
	const answers = {
		'/v1/me': { id: 'm', role: 'moderator', mfa_passed: true, csrf_token: 'x' },
		'/v1/moderation/items/i': item,
		'/v1/projects/p': project,
		'/v1/projects/p/versions': { items: [version] }
	};
	const approvable = async (broken: object) => {
		mock.restore();
		serve({ ...answers, ...broken });
		return (await review(event as never)).approvable;
	};
	expect(await approvable({})).toBe(true);
	expect(await approvable({ '/v1/projects/p': 503 })).toBe(false);
	expect(await approvable({ '/v1/projects/p/versions': 503 })).toBe(false);
});

test("a view is the visitor's, and only of what strangers can see", async () => {
	const sent: Request[] = [];
	spyOn(globalThis, 'fetch').mockImplementation((async (url: string, init: RequestInit) => {
		sent.push(new Request(url, init));
		return new Response(null, { status: 204 });
	}) as unknown as typeof fetch);
	const view = (project: object, headers: Record<string, string> = {}, method = 'GET') =>
		recordView(
			{ ...visitor, request: new Request('http://web/', { method, headers }) } as never,
			{ id: 'p', visibility: 'public', ...project } as never
		);
	view({ visibility: 'draft' });
	view({ visibility: 'hidden' });
	view({ member_role: 'viewer' }); // the team looking at its own page earns nothing
	view({}, {}, 'POST');
	view({}, { 'sec-purpose': 'prefetch' });
	view({}, { 'x-refresh': '1' }); // the page brings itself up to date
	expect(sent).toEqual([]);
	view({}, { 'user-agent': 'Firefox', 'cf-ipcountry': 'ID' });
	expect(sent.length).toBe(1);
	const [request] = sent;
	expect(request!.url).toBe('http://analytics/v1/views');
	expect(request!.headers.get('authorization')).toBe('Bearer shared-with-analytics');
	expect(request!.headers.get('x-forwarded-for')).toBe('192.0.2.1');
	expect(request!.headers.get('user-agent')).toBe('Firefox');
	expect(request!.headers.get('cf-ipcountry')).toBe('ID');
	expect(await request!.json()).toEqual({ project_id: 'p' });
});

test('the revenue pages are for administrators with two-factor only', async () => {
	const event = {
		...visitor,
		url: new URL('http://web/admin/revenue'),
		request: { method: 'GET' },
		locals: {}
	};
	const as = async (role: string, mfa_passed = true) => {
		mock.restore();
		serve({ '/v1/me': { id: 'm', role, mfa_passed, csrf_token: 'x' } });
		return admin({ ...event, locals: {} } as never).then(
			() => 200,
			(e: { status: number }) => e.status
		);
	};
	expect(await as('admin')).toBe(200);
	expect(await as('moderator')).toBe(404);
	expect(await as('user')).toBe(404);
	expect(await as('admin', false)).toBe(303);
});

test('says what the versions of a project run on together', () => {
	const version = (side: 'client' | 'server' | 'both', game_versions: string[], loaders: string[]) => ({
		...{ side, game_versions, loaders }
	});
	expect(
		runsOn([version('both', ['1.9', '1.21'], ['quilt', 'fabric']), version('both', ['1.21'], ['fabric'])])
	).toEqual({ gameVersions: ['1.21', '1.9'], loaders: ['fabric', 'quilt'], side: 'both' });
	expect(runsOn([version('client', [], []), version('server', [], [])]).side).toBeNull();
	expect(runsOn([])).toEqual({ gameVersions: [], loaders: [], side: null });
});

test('the address of the search is read as filters', () => {
	const of = (query: string) => read(new URLSearchParams(query));
	expect(of('loader=fabric&loader=&loader=fabric&loader=quilt').loader).toEqual(['fabric', 'quilt']);
	// Without scripts both sides of one can be on.
	expect(of('loader=fabric&not_loader=fabric&not_loader=forge').not_loader).toEqual(['forge']);
	expect(of('depends_on=+cavern-lib+').depends_on).toBe('cavern-lib');
});

test('categories under one heading are alternatives', () => {
	const known = [
		{ id: '16x', heading: 'Resolution' },
		{ id: '32x', heading: 'Resolution' },
		{ id: 'simple', heading: '' }
	];
	const asked = sets(['16x', 'simple', '32x', 'gone'], known);
	expect(asked).toHaveLength(2);
	expect(asked).toContainEqual({ heading: 'Resolution', ids: ['16x', '32x'] });
	expect(asked).toContainEqual({ heading: '', ids: ['simple', 'gone'] });
});
