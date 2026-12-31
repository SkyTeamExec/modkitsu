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
	// These are the files themselves, which no table of JSON answers has.
	const { items } = (await as('kitsune', 'GET', '/v1/servers')).body;
	const file = await handle(
		new Request(`${site}/v1/servers/${items[0].id}/files/content?path=server.properties`, {
			headers: { cookie: '__Host-session=kitsune' }
		})
	);
	expect(await file.text()).toContain('server-port=');
	calls.delete('GET /v1/servers/{id}/files/content');
	calls.delete('GET /v1/users/{user}/skins/{id}');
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
	const { id } = (
		await as('kitsune', 'POST', '/v1/projects', {
			type: 'mod',
			slug: 'first-one',
			title: 'First',
			summary: 'x',
			license: 'MIT'
		})
	).body;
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
	expect(item.kind).toBe('project');
	const testing = `${site}/v1/versions/${version}/test-download?sha512=${item.files[0].sha512}`;
	expect((await handle(new Request(testing))).status).toBe(404);
	expect((await as('kitsune', 'GET', '/v1/projects/first-one')).body.approved).toBe(false);
	expect((await as('kitsune', 'GET', '/v1/moderation/queue')).status).toBe(403);
	await as('momiji', 'POST', `/v1/moderation/items/${item.id}/decision`, {
		decision: 'approve',
		reason: 'ok'
	});
	const file = await handle(new Request(`${site}/v1/versions/${version}/download`));
	expect(await file.text()).toBe('abc');
	expect((await as('kitsune', 'GET', '/v1/me/notifications')).body.items[0].message).toContain(
		'First was approved'
	);
	expect((await as('', 'GET', '/v1/projects/first-one')).body).toMatchObject({
		...{ visibility: 'public', approved: true }
	});
});

test('a person can change name and picture, and others see it', async () => {
	expect((await as('player', 'PATCH', '/v1/me', { username: 'maple' })).body.code).toBe('username_taken');
	const renamed = await as('player', 'PATCH', '/v1/me', { username: 'finch', display_name: 'Finch' });
	expect(renamed.headers.get('set-cookie')).toStartWith('__Host-session=finch;');
	const headers = { cookie: '__Host-session=finch', 'content-type': 'image/png' };
	const put = await handle(new Request(`${site}/v1/me/avatar`, { method: 'PUT', headers, body: 'picture' }));
	const { avatar_url } = (await put.json()) as { avatar_url: string };
	expect((await as('', 'GET', '/v1/users/finch')).body).toMatchObject({ display_name: 'Finch', avatar_url });
	expect(await (await handle(new Request(site + avatar_url))).text()).toBe('picture');
	await as('finch', 'DELETE', '/v1/me/avatar');
	expect((await as('', 'GET', '/v1/users/finch')).body.avatar_url).toBe('');
	expect((await as('kitsune', 'GET', '/v1/users')).status).toBe(403);
	expect((await as('tanuki', 'GET', '/v1/users?q=fi')).body.items).toHaveLength(1);
});

test('search has numbered pages and trending its own order', async () => {
	const second = (await as('', 'GET', '/v1/search?page=2&limit=20')).body;
	expect(second.total).toBeGreaterThan(40);
	expect(second.items).toHaveLength(20);
	expect((await as('', 'GET', '/v1/search?page=0')).body.code).toBe('invalid_page');
	const weeks = (await as('', 'GET', '/v1/projects?sort=trending&limit=10')).body.items.map(
		(p: { downloads_week: number }) => p.downloads_week
	);
	expect(weeks).toEqual(weeks.toSorted((a: number, b: number) => b - a));
	expect((await find('', 'deep-dread')).authors).toHaveLength(2);
});

test('pictures come for sample and uploaded hashes', async () => {
	const { icon } = await find('', 'deep-dread');
	const picture = await handle(new Request(`${site}/signature/rs:fill:96:96/plain/own:${icon}@avif`));
	expect(picture.headers.get('content-type')).toBe('image/svg+xml');
});

test('administrators manage the lists, and what uses an entry follows', async () => {
	const entry = { kind: 'loader', id: 'new-loader', name: 'New Loader' };
	expect((await as('kitsune', 'POST', '/v1/tags', entry)).status).toBe(403);
	expect((await as('tanuki', 'POST', '/v1/tags', entry)).status).toBe(200);
	expect((await as('tanuki', 'POST', '/v1/tags', entry)).body.code).toBe('tag_exists');
	await as('tanuki', 'PATCH', '/v1/tags/category/mobs', { id: 'creatures', name: 'Creatures' });
	const { categories, featured_categories } = await find('', 'deep-dread');
	expect(categories).toEqual(['adventure', 'creatures', 'cursed']);
	expect(featured_categories).toEqual(['adventure', 'creatures']);
	await as('tanuki', 'DELETE', '/v1/tags/category/creatures');
	expect((await find('', 'deep-dread')).categories).toEqual(['adventure', 'cursed']);
	const ids = (await as('', 'GET', '/v1/tags')).body.items.map((t: { id: string }) => t.id);
	expect(ids).toContain('new-loader');
	expect(ids).not.toContain('mobs');
});

test('categories filter the search, and at most three are featured', async () => {
	const { id } = await find('kitsune', 'deep-dread');
	const change = (body: object) => as('kitsune', 'PATCH', `/v1/projects/${id}`, body);
	expect((await change({ categories: ['nothing'] })).body.code).toBe('invalid_categories');
	const four = ['food', 'magic', 'mobs', 'social'];
	expect((await change({ categories: four, featured_categories: four })).body.code).toBe('invalid_featured');
	expect((await change({ categories: four, featured_categories: ['social'] })).body.categories).toEqual([
		...['social', 'food', 'magic', 'mobs']
	]);
	const slugs = (await as('', 'GET', '/v1/search?category=magic')).body.items.map(
		(i: { slug: string }) => i.slug
	);
	expect(slugs).toEqual(['deep-dread']);
	const library = await find('', 'cavern-lib');
	const users = await as('', 'GET', `/v1/projects?depends_on=${library.id}`);
	expect(users.body.items.map((p: { slug: string }) => p.slug)).toEqual(['deep-dread']);
});

test('an organization gives its members their role in its projects', async () => {
	const { id, members } = (await as('kitsune', 'GET', '/v1/organizations/cave-club')).body;
	expect(members).toHaveLength(3);
	expect((await as('', 'GET', '/v1/organizations/cave-club')).body.members).toHaveLength(2);
	expect((await find('rowan', 'cavern-lib')).member_role).toBeUndefined();
	await as('rowan', 'POST', `/v1/organizations/${id}/members/accept`);
	expect((await find('rowan', 'cavern-lib')).member_role).toBe('uploader');
	const mine = (await as('kitsune', 'GET', '/v1/me')).body.id;
	const alone = await as('kitsune', 'DELETE', `/v1/organizations/${id}/members/${mine}`);
	expect(alone.body.code).toBe('last_owner');
	expect((await as('maple', 'DELETE', `/v1/organizations/${id}`)).status).toBe(403);
	expect((await as('momiji', 'DELETE', `/v1/organizations/${id}`)).status).toBe(204);
	expect((await find('', 'cavern-lib')).organization).toBeNull();
});

test('one season is on at a time, by an administrator or by the date', async () => {
	const patch = (body: object, who = 'tanuki') => as(who, 'PATCH', '/v1/season', body);
	const now = async () => (await as('', 'GET', '/v1/season')).body.season;
	expect(await now()).toBe('none');
	expect((await patch({ chosen: 'snow' }, 'momiji')).status).toBe(403);
	expect((await patch({ chosen: 'rain' })).body.code).toBe('invalid_season');
	await patch({ chosen: 'snow' });
	expect(await now()).toBe('snow');
	const day = (days: number) => new Date(Date.now() + days * 86_400_000).toJSON().slice(5, 10);
	await patch({ scheduled: true, periods: [{ season: 'summer', starts: day(-2), ends: day(2) }] });
	expect(await now()).toBe('summer');
	await patch({ periods: [{ season: 'summer', starts: day(5), ends: day(9) }] });
	expect(await now()).toBe('none');
	await patch({ scheduled: false });
	expect(await now()).toBe('snow');
	const bad = [
		[{ season: 'snow', starts: '02-30', ends: '03-01' }],
		[
			{ season: 'snow', starts: '12-01', ends: '03-01' },
			{ season: 'spring', starts: '03-01', ends: '05-31' }
		]
	];
	for (const periods of bad) expect((await patch({ periods })).body.code).toBe('invalid_period');
});

test('collections are seen by whom their owner allows', async () => {
	const made = await as('kitsune', 'POST', '/v1/collections', { name: 'Mine' });
	expect(made).toMatchObject({ body: { name: 'Mine', visibility: 'private', projects: 0 } });
	const one = `/v1/collections/${made.body.id}`;
	const { id } = await find('', 'deep-dread');
	expect((await as('kitsune', 'PUT', `${one}/projects/${id}`)).status).toBe(204);
	const list = (user: string) => as(user, 'GET', `/v1/collections?owner=${made.body.owner_id}&project=${id}`);
	const names = async (user: string) => (await list(user)).body.items.map((c: { name: string }) => c.name);
	expect(await names('kitsune')).toContain('Mine');
	expect(await names('player')).not.toContain('Mine');
	expect((await as('player', 'GET', one)).status).toBe(404);
	await as('kitsune', 'PATCH', one, { visibility: 'unlisted' });
	expect((await as('', 'GET', one)).body.project_ids).toEqual([id]);
	expect(await names('player')).not.toContain('Mine');
	expect((await as('player', 'PATCH', one, { name: 'Theirs' })).status).toBe(403);
	expect((await as('player', 'DELETE', one)).status).toBe(403);
	expect((await as('momiji', 'DELETE', one)).status).toBe(204);
});

test('followers are counted', async () => {
	const { id } = await find('', 'deep-dread');
	const count = async () => (await as('', 'GET', `/v1/followers?project=${id}`)).body.items[0].followers;
	const before = await count();
	await as('kitsune', 'PUT', `/v1/projects/${id}/follow`);
	expect(await count()).toBe(before + 1);
});

test('search counts, leaves out and follows dependencies', async () => {
	const search = async (query: string) => (await as('', 'GET', `/v1/search?limit=100&${query}`)).body;
	const all = await search('type=mod&facets=true');
	const fabric = all.facets.loader.fabric;
	expect((await search('type=mod&loader=fabric')).total).toBe(fabric);
	// A filter does not count itself out.
	expect((await search('type=mod&loader=fabric&facets=true')).facets.loader).toEqual(all.facets.loader);
	expect((await search('type=mod&not_loader=fabric')).total).toBe(all.total - fabric);
	const { id } = await find('', 'cavern-lib');
	const users = (await search(`depends_on=${id}`)).items.map((i: { slug: string }) => i.slug);
	expect(users).toContain('deep-dread');
	expect((await search('q=caves&facets=true')).facets).toBeUndefined();
});

test('skins: the one that is worn is on the profile', async () => {
	const png = new Uint8Array(24);
	png[19] = png[23] = 64;
	const add = async (body: Uint8Array<ArrayBuffer>, kind = 'skins') => {
		const headers = { cookie: '__Host-session=kitsune', 'content-type': 'image/png' };
		const url = `${site}/v1/me/${kind}?name=Fox&slim=true`;
		const answer = await handle(new Request(url, { method: 'POST', headers, body }));
		return (await answer.json()) as { id: string; code: string; url: string };
	};
	expect((await add(new Uint8Array(24))).code).toBe('invalid_skin');
	const { id, url } = await add(png);
	expect((await as('', 'GET', '/v1/users/kitsune/skin')).status).toBe(404);
	expect((await as('player', 'PUT', '/v1/me/skins/active', { id })).status).toBe(404);
	await as('kitsune', 'PUT', '/v1/me/skins/active', { id });
	expect((await as('', 'GET', '/v1/users/kitsune/skin')).body).toEqual({ slim: true, url });
	expect((await handle(new Request(site + url))).headers.get('content-type')).toBe('image/png');
	expect((await add(png, 'capes')).code).toBe('invalid_cape');
	const cape = await add(png.with(23, 32), 'capes');
	expect((await as('kitsune', 'PUT', '/v1/me/skins/active', { id: cape.id })).status).toBe(404);
	await as('kitsune', 'PUT', '/v1/me/capes/active', { id: cape.id });
	expect((await as('', 'GET', '/v1/users/kitsune/skin')).body).toEqual({ slim: true, url, cape: cape.url });
	await as('kitsune', 'DELETE', '/v1/me/capes/active');
	expect((await as('', 'GET', '/v1/users/kitsune/skin')).body).toEqual({ slim: true, url });
	await as('player', 'DELETE', `/v1/me/skins/${id}`);
	expect((await as('kitsune', 'GET', '/v1/me/skins')).body.items).toHaveLength(1);
});

test('the buttons of the server pages have an answer', async () => {
	// Their addresses are put together, so they are found by their shape.
	const known = Object.keys(routes).map((route) => {
		const [method, path] = route.split(' ') as [string, string];
		return [method, new RegExp(`^${path.replace(/\{[^}]+\}/g, '[^/]+')}$`)] as const;
	});
	for (const [method, path] of [
		['POST', '/v1/nodes/enrollments'],
		...['PATCH', 'DELETE'].flatMap((m) => [
			...['nodes', 'servers', 'nodes/x/members', 'servers/x/members'].map((p) => [m, `/v1/${p}/y`]),
			[m, '/v1/servers/x/content'],
			[m, '/v1/admin/fleet/relays/x']
		]),
		...['', '/x/power', '/x/reinstall', '/x/console', '/x/files', '/x/content', '/x/members'].map((p) => [
			'POST',
			`/v1/servers${p}`
		]),
		['POST', '/v1/nodes/x/members'],
		['POST', '/v1/me/server-invitations/x/accept'],
		...['GET', 'POST'].map((m) => [m, '/v1/servers/x/snapshots']),
		['POST', '/v1/servers/x/snapshots/y/restore'],
		['DELETE', '/v1/servers/x/snapshots/y'],
		...['POST', 'DELETE'].map((m) => [m, '/v1/me/subscription']),
		...['pay', 'capture'].map((part) => ['POST', `/v1/me/invoices/x/${part}`]),
		['DELETE', '/v1/me/server-invitations/x'],
		['PUT', '/v1/admin/fleet/settings'],
		['PUT', '/v1/admin/fleet/users/x/plan'],
		['POST', '/v1/admin/fleet/plans'],
		['PATCH', '/v1/admin/fleet/plans/x'],
		['POST', '/v1/admin/fleet/relays']
	] as [string, string][])
		expect([method, path, known.some(([m, p]) => m === method && p.test(path))]).toEqual([
			method,
			path,
			true
		]);
});

test('servers take plugins, files and commands', async () => {
	const [server] = (await as('kitsune', 'GET', '/v1/servers')).body.items;
	const at = `/v1/servers/${server.id}`;
	const found = (await as('kitsune', 'GET', '/v1/content/search?type=plugin&loader=paper')).body.items;
	expect(found.length).toBeGreaterThan(1);
	const wanted = found.at(-1);
	const install = { source: wanted.sources[0].source, project_id: wanted.id };
	expect((await as('kitsune', 'POST', `${at}/content`, install)).body.items).toHaveLength(1);
	const listed = (await as('kitsune', 'GET', `${at}/content`)).body.items;
	expect(listed.at(-1).title).toBe(wanted.title);
	expect((await as('kitsune', 'GET', `${at}/content/updates`)).body.items).toHaveLength(1);

	const file = `${at}/files/content?path=notes.txt`;
	const headers = { cookie: '__Host-session=kitsune' };
	await handle(new Request(site + file, { method: 'PUT', headers, body: 'not: json' }));
	expect(await (await handle(new Request(site + file, { headers }))).text()).toBe('not: json');
	expect((await handle(new Request(site + file))).status).toBe(401);

	expect((await as('kitsune', 'POST', `${at}/power`, { action: 'stop' })).status).toBe(204);
	expect((await as('kitsune', 'GET', at)).body.status).toBe('stopping');
	expect((await as('kitsune', 'GET', '/v1/admin/fleet/overview')).status).toBe(403);
	const { income } = (await as('tanuki', 'GET', '/v1/admin/fleet/overview')).body;
	expect(income).toHaveLength(12);
});

test('a plan is paid for, and snapshots come and go', async () => {
	expect((await as('player', 'GET', '/v1/me/plan')).body).toMatchObject({
		is_default: true,
		expires_at: null
	});
	const { items } = (await as('kitsune', 'GET', '/v1/plans')).body;
	const city = items.at(-1);
	const made = (await as('kitsune', 'POST', '/v1/me/subscription', { plan_id: city.id })).body;
	const at = `/v1/me/invoices/${made.id}`;
	expect((await as('kitsune', 'POST', `${at}/pay`)).body.url).toContain(made.id);
	expect((await as('kitsune', 'POST', `${at}/capture`)).body.status).toBe('paid');
	expect((await as('kitsune', 'POST', `${at}/pay`)).status).toBe(409);
	const open = (await as('kitsune', 'GET', '/v1/me/invoices')).body.items.filter(
		(i: { status: string }) => i.status === 'open'
	);
	expect(open).toHaveLength(0);

	const [server] = (await as('kitsune', 'GET', '/v1/servers?q=copper')).body.items;
	expect(server.name).toBe('Copper Valley');
	const shots = `/v1/servers/${server.id}/snapshots`;
	const before = (await as('kitsune', 'GET', shots)).body.items;
	expect((await as('kitsune', 'DELETE', `${shots}/${before[0].name}`)).status).toBe(204);
	expect((await as('kitsune', 'GET', shots)).body.items).toHaveLength(before.length - 1);
});

test('a relay has a page and figures for every range', async () => {
	const { items } = (await as('tanuki', 'GET', '/v1/admin/fleet/relays')).body;
	const at = `/v1/admin/fleet/relays/${items[0].id}`;
	expect((await as('tanuki', 'GET', at)).body.node_list).toHaveLength(1);
	for (const [range, step] of [
		['1h', 60],
		['30d', 7200]
	]) {
		const { body } = await as('tanuki', 'GET', `${at}/metrics?range=${range}`);
		expect(body.step_seconds).toBe(step);
		expect(body.sent_total).toBeGreaterThan(0);
	}
});

test('somebody asks to join a private server and is let in', async () => {
	const { items } = (await as('kitsune', 'GET', '/v1/servers')).body;
	const server = items.find((s: { public: boolean; owner_id: string }) => !s.public);
	const page = `/v1/play/${server.code}`;
	const { id } = (await as('tanuki', 'GET', '/v1/me')).body;
	expect((await as('tanuki', 'GET', page)).body).toMatchObject({ may_join: false, asked: '' });
	expect((await as('tanuki', 'POST', `${page}/request`)).status).toBeLessThan(300);
	expect((await as('tanuki', 'GET', page)).body.asked).toBe('pending');
	expect((await as('tanuki', 'POST', `${page}/request`)).status).toBe(409);
	const requests = `/v1/servers/${server.id}/requests`;
	expect((await as('kitsune', 'POST', `${requests}/${id}`)).status).toBe(204);
	expect((await as('tanuki', 'GET', page)).body).toMatchObject({ may_join: true, asked: '' });
});
