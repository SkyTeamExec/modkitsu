// `bun run dev` without a .env: answers like the services, from data that lives in the dev
// server's memory. vite.config.ts starts it; no build contains it. The types come from the API's
// description, so `bun run check` fails when an answer no longer has the right shape.
// shortcut: one set of data for everybody on this dev server, keep one per session if people ever share it.
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import type { AddressInfo } from 'node:net';
import { Readable, type Duplex } from 'node:stream';
import type { components, paths } from '../src/lib/api/schema.d.ts';
import free from '../src/lib/skin/free.json' with { type: 'json' };
import { fee } from '../src/lib/payouts.ts';
import { hash, newId, sampleData, type Data } from './data.ts';

type Schemas = components['schemas'];
type Role = Schemas['member']['role'];
type Provider = Schemas['provider'];

let db: Data = sampleData();
/** Back to how it began. */
export const reset = () => void (db = sampleData());

class Refusal extends Error {
	constructor(
		readonly status: number,
		readonly code: string,
		detail = code.replaceAll('_', ' ')
	) {
		super(detail);
	}
}
const missing = () => new Refusal(404, 'not_found');
function check(good: unknown, code: string, detail?: string, status = 422): asserts good {
	if (!good) throw new Refusal(status, code, detail);
}

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
type Operation<P extends keyof paths, M extends Method> = paths[P][Lowercase<M> & keyof paths[P]];
type Json<T> = T extends { content: { 'application/json': infer Body } } ? Body : never;
type Answer<P extends keyof paths, M extends Method> =
	Operation<P, M> extends { responses: infer R } ? Json<R[keyof R & (200 | 201)]> : never;
type Asked<P extends keyof paths, M extends Method> =
	Operation<P, M> extends { requestBody?: infer B } ? Json<NonNullable<B>> : undefined;

type Call<Body = unknown> = {
	query: URLSearchParams;
	/** Path parameters in order. */
	ids: string[];
	body: Body;
	origin: string;
	/** Who asks, or a refusal. */
	user: () => Data['users'][number];
	/** Who asks, or nothing. */
	viewer?: Data['users'][number];
	/** The session waits for a second step. */
	owesCode: boolean;
	setSession: (value: string) => void;
};

export const routes: Record<string, (call: Call) => unknown> = {};
function on<M extends Method, P extends keyof paths>(
	method: M,
	path: P,
	answer: (call: Call<Asked<P, M>>) => [Answer<P, M>] extends [never] ? void : Answer<P, M>
) {
	routes[`${method} ${path}`] = answer as (call: Call) => unknown;
}

function page<T>(items: T[], query: URLSearchParams) {
	const from = Number(query.get('cursor') ?? 0);
	const to = from + Number(query.get('limit') ?? 20);
	return { items: items.slice(from, to), next_cursor: to < items.length ? String(to) : null };
}
const now = () => new Date().toISOString();
const isStaff = (user?: { role: string }) => user?.role === 'moderator' || user?.role === 'admin';
const ranks: Role[] = ['viewer', 'uploader', 'maintainer', 'owner'];

function person(name: string) {
	const user = db.users.find((u) => u.id === name || u.username.toLowerCase() === name?.toLowerCase());
	if (!user) throw missing();
	return user;
}
type Organization = Data['organizations'][number];
/** A person's own role in a project, or the one they have through its organization if that is higher. */
const roleOf = (p: Data['projects'][number], user?: { id: string }) =>
	[...p.members, ...(p.organization?.members ?? [])]
		.filter((m) => m.user_id === user?.id && m.accepted)
		.map((m) => m.role)
		.sort((a, b) => ranks.indexOf(b) - ranks.indexOf(a))[0];

/** The project if the caller may see it, or if their role is at least `need`. */
function project(call: Pick<Call, 'viewer' | 'ids' | 'user'>, need?: Role, key = call.ids[0]) {
	const found = db.projects.find((p) => p.id === key || p.slug === key);
	const role = found && roleOf(found, call.viewer);
	const open = found?.visibility === 'public' || found?.visibility === 'unlisted';
	if (!found || (!open && !role && !isStaff(call.viewer))) throw missing();
	if (need) {
		call.user();
		check(role && ranks.indexOf(role) >= ranks.indexOf(need), 'forbidden', 'your role is too low', 403);
	}
	return found;
}
/** It has passed its review, so the scan alone decides about its versions. */
const approved = (p: { id: string }) => db.versions.some((v) => v.project_id === p.id && v.published_at);
function shown(p: Data['projects'][number], viewer?: { id: string }): Schemas['project'] {
	const role = roleOf(p, viewer);
	const { id, slug, name, icon } = p.organization ?? {};
	const organization = p.organization && ({ id, slug, name, icon } as Schemas['project']['organization']);
	// What JSON leaves out is not sent.
	return {
		...p,
		approved: approved(p),
		...{ members: undefined, week: undefined, organization },
		...(role && { member_role: role })
	};
}
/** What everybody may know about a person. */
const profile = ({ id, username, display_name, avatar, created_at }: Data['users'][number]) => ({
	...{ id, username, display_name, created_at },
	avatar_url: avatar && `/v1/users/${id}/avatar?v=${avatar.slice(0, 16)}`
});
function version(id = '') {
	const found = db.versions.find((v) => v.id === id);
	if (!found) throw missing();
	return found;
}
function staff(call: Call<never> | Call, role?: 'admin') {
	const user = call.user();
	check(user.mfa && (role ? user.role === role : isStaff(user)), 'forbidden', 'not for you', 403);
	return user;
}
function tell(users: string[], kind: Data['notifications'][number]['kind'], message: string, link: string) {
	for (const user_id of users)
		db.notifications.unshift({ user_id, id: newId(), kind, message, link, created_at: now(), read: false });
}
const team = (p: Data['projects'][number]) => p.members.filter((m) => m.accepted).map((m) => m.user_id);
const totalShare = (members: { share_bps: number }[]) => members.reduce((sum, m) => sum + m.share_bps, 0);

// Accounts

on('GET', '/v1/me', (call) => {
	if (call.owesCode) return { mfa_required: true as const, csrf_token: 'sample' };
	const { mfa, role } = call.user();
	const email = `${call.user().username}@example.com`;
	return { ...profile(call.user()), email, role, csrf_token: 'sample', mfa_enabled: mfa, mfa_passed: mfa };
});
on('GET', '/v1/auth/providers', () => ({
	items: [...(['github', 'discord', 'google', 'gitlab', 'microsoft', 'modrinth', 'steam'] as const)]
}));
// As if somebody came from Discord for the first time, with the address of an account: /signin/link.
on('GET', '/v1/auth/pending', () => ({
	provider: 'discord' as const,
	email: 'kitsune@example.com',
	with: ['github' as const, 'google' as const]
}));
on('POST', '/v1/me/accounts/pending', (call) => {
	call.user();
	return { redirect: '/settings/accounts' };
});
on('PATCH', '/v1/me', (call) => {
	const me = call.user();
	const { username = me.username, display_name = me.display_name } = call.body;
	check(/^[A-Za-z0-9_-]{3,32}$/.test(username), 'invalid_username');
	check(display_name.trim() && display_name.length <= 64, 'invalid_display_name');
	const taken = db.users.some((u) => u !== me && u.username.toLowerCase() === username.toLowerCase());
	check(!taken, 'username_taken', undefined, 409);
	// The sample session is the user name.
	if (username !== me.username) call.setSession(username);
	Object.assign(me, { username, display_name: display_name.trim() });
	return profile(me);
});
on('PUT', '/v1/me/avatar', (call) => {
	const data = call.body as unknown as Uint8Array;
	check(data.length <= 1 << 20, 'too_large', undefined, 413);
	const me = call.user();
	me.avatar = hash(data);
	db.blobs.set(me.avatar, data);
	return { avatar_url: profile(me).avatar_url };
});
on('DELETE', '/v1/me/avatar', (call) => {
	call.user().avatar = '';
});
on('DELETE', '/v1/me', (call) => {
	const { id } = call.user();
	db.users = db.users.filter((u) => u.id !== id);
	call.setSession('');
});
on('POST', '/v1/auth/logout', ({ setSession }) => setSession(''));
on('POST', '/v1/auth/mfa', (call) => {
	check(call.body.code !== '000000', 'invalid_code');
	call.setSession(call.viewer!.username);
	return undefined as never;
});
on('GET', '/v1/users/{user}', ({ ids }) => profile(person(ids[0]!)));
on('GET', '/v1/users', (call) => {
	staff(call, 'admin');
	const start = call.query.get('q') ?? '';
	const items = db.users
		.filter((u) => u.username.startsWith(start))
		.sort((a, b) => a.username.localeCompare(b.username));
	return page(
		items.map((u) => ({
			...{ ...profile(u), role: u.role, mfa: u.mfa },
			...{ providers: [...db.accounts(u.id)].sort(), last_sign_in: u.role === 'user' ? null : now() }
		})),
		call.query
	);
});
on('PUT', '/v1/users/{id}/role', (call) => {
	const me = staff(call, 'admin');
	const them = person(call.ids[0]!);
	check(them !== me, 'own_role', 'nobody changes their own role', 409);
	them.role = call.body.role;
	return undefined as never;
});
on('POST', '/v1/me/mfa/totp', (call) => {
	const secret = 'JBSWY3DPEHPK3PXP';
	const url = `otpauth://totp/ModKitsu:${call.user().username}?secret=${secret}&issuer=ModKitsu`;
	return { secret, otpauth_url: url };
});
// Any six digits do, except 000000, which shows the error.
on('POST', '/v1/me/mfa/totp/confirm', (call) => {
	check(call.body.code !== '000000', 'invalid_code');
	call.user().mfa = true;
	return undefined as never;
});
on('DELETE', '/v1/me/mfa/totp', (call) => {
	check(call.body.code !== '000000', 'invalid_code');
	call.user().mfa = false;
	return undefined as never;
});
on('GET', '/v1/me/accounts', (call) => ({ items: [...db.accounts(call.user().id)].sort() }));
on('POST', '/v1/me/accounts/{provider}', (call) => {
	// No provider to ask here: it is as if it had said yes.
	const provider = call.ids[0] as Provider;
	db.accounts(call.user().id).add(provider);
	return { url: `/settings/accounts?linked=${provider}` };
});
on('DELETE', '/v1/me/accounts/{provider}', (call) => {
	const mine = db.accounts(call.user().id);
	check(mine.size > 1, 'last_account', undefined, 409);
	mine.delete(call.ids[0] as Provider);
});
// One list for everybody: there is no signing in on a second device here.
on('GET', '/v1/me/sessions', () => ({ items: db.sessions, next_cursor: null }));
on('DELETE', '/v1/me/sessions', () => {
	db.sessions = db.sessions.filter((s) => s.current);
});
on('DELETE', '/v1/me/sessions/{id}', ({ ids }) => {
	db.sessions = db.sessions.filter((s) => s.id !== ids[0]);
});
on('POST', '/v1/auth/launcher', (call) => {
	call.user();
	check(/^[\w-]{43}$/.test(call.body.challenge), 'invalid_challenge');
	return { code: 'sample' };
});

// Skins

const skin = ({ user_id, id, name, slim, edition = 'java', active, created_at }: Data['skins'][number]) => ({
	...{ id, name, slim, edition, active, created_at },
	url: `/v1/users/${user_id}/skins/${id}`
});
const skinsOf = (id: string, cape: boolean) => db.skins.filter((s) => s.user_id === id && s.cape === cape);
for (const [kind, cape] of [
	['skins', false],
	['capes', true]
] as const) {
	on('GET', `/v1/me/${kind}`, (call) => ({ items: skinsOf(call.user().id, cape).map(skin) }));
	on('POST', `/v1/me/${kind}`, (call) => {
		const data = call.body as unknown as Uint8Array;
		const user_id = call.user().id;
		// There is one cape, and it is kept once.
		const kept = cape && skinsOf(user_id, true)[0];
		if (kept) return skin(kept);
		check(skinsOf(user_id, cape).length < 30, 'too_many_skins', `you can keep 30 ${kind}`, 409);
		// The size of a PNG is at a fixed place in it.
		const [width, height] = [data[19], data[23]];
		const fits = width === 64 && (height === 32 || (height === 64 && !cape));
		check(fits, cape ? 'invalid_cape' : 'invalid_skin');
		const made = {
			...{ user_id, id: newId(), name: call.query.get('name') ?? '', cape },
			...{ slim: call.query.get('slim') === 'true', active: false, created_at: now() },
			edition: call.query.get('edition') === 'bedrock' ? ('bedrock' as const) : ('java' as const)
		};
		db.blobs.set(made.id, data);
		db.skins.unshift(made);
		return skin(made);
	});
	on('PUT', `/v1/me/${kind}/active`, (call) => {
		const mine = skinsOf(call.user().id, cape);
		if (!mine.some((s) => s.id === call.body.id && s.edition !== 'bedrock')) throw missing();
		for (const s of mine) s.active = s.id === call.body.id;
		return undefined as never;
	});
	on('DELETE', `/v1/me/${kind}/{id}`, (call) => {
		const mine = skinsOf(call.user().id, cape);
		db.skins = db.skins.filter((s) => s.id !== call.ids[0] || !mine.includes(s));
	});
}
on('DELETE', '/v1/me/capes/active', (call) => {
	for (const s of skinsOf(call.user().id, true)) s.active = false;
});
on('GET', '/v1/users/{user}/skin', ({ ids }) => {
	const [worn, cape] = [false, true].map((kind) => skinsOf(person(ids[0]!).id, kind).find((s) => s.active));
	if (!worn) throw missing();
	return { slim: worn.slim, url: skin(worn).url, ...(cape && { cape: skin(cape).url }) };
});
on('GET', '/v1/me/tokens', (call) => {
	const { id } = call.user();
	return page(
		db.tokens.filter((t) => t.user_id === id),
		call.query
	);
});
on('POST', '/v1/me/tokens', (call) => {
	const { name, scopes, expires_in_days: days = 90 } = call.body;
	check(name && name.length <= 100, 'invalid_name', 'name must be 1 to 100 characters');
	check(scopes.length, 'invalid_scopes', 'choose at least one scope');
	check(days >= 1 && days <= 365, 'invalid_expiry', 'expiry must be 1 to 365 days');
	const expires_at = new Date(Date.now() + days * 86_400_000).toISOString();
	const token = { id: newId(), name, scopes: [...scopes], created_at: now(), expires_at, last_used_at: null };
	db.tokens.unshift({ user_id: call.user().id, ...token } as unknown as Data['tokens'][number]);
	return { ...token, token: 'mk_sample_this_is_not_a_real_token' };
});
on('DELETE', '/v1/me/tokens/{id}', ({ ids }) => {
	db.tokens = db.tokens.filter((t) => t.id !== ids[0]);
});

// Notifications

on('GET', '/v1/me/notifications', (call) => {
	const { id } = call.user();
	const mine = db.notifications.filter((n) => n.user_id === id);
	return { ...page(mine, call.query), unread: mine.filter((n) => !n.read).length };
});
on('POST', '/v1/me/notifications/read', (call) => {
	const { id } = call.user();
	const { ids } = call.body;
	for (const n of db.notifications) if (n.user_id === id && (!ids || ids.includes(n.id))) n.read = true;
});
on('GET', '/v1/me/notification-preferences', (call) => ({
	items:
		db.preferences.get(call.user().id) ??
		(['new_version', 'comment', 'decision', 'security', 'revenue', 'server', 'friend'] as const).map(
			(kind) => ({
				...{ kind, inbox: true, email: kind === 'security' }
			})
		)
}));
on('PUT', '/v1/me/notification-preferences', (call) => {
	db.preferences.set(call.user().id, call.body.items);
});

// Projects and teams

function checkProject(body: Partial<Record<'title' | 'summary' | 'license' | 'body_md', string>>) {
	const { title = 'x', summary = 'x', license = 'x', body_md = '' } = body;
	check(title.length >= 1 && title.length <= 100, 'invalid_title', 'title must be 1 to 100 characters');
	check(
		summary.length >= 1 && summary.length <= 300,
		'invalid_summary',
		'summary must be 1 to 300 characters'
	);
	check(/^[\w.+-]+$/.test(license), 'invalid_license', 'license must be an SPDX identifier');
	check(body_md.length <= 65_536, 'invalid_body');
}
const listedTag = (kind: Schemas['tag']['kind']) => (id: string) =>
	db.tags.some((t) => t.kind === kind && t.id === id);
/** Checks what changes, and puts the featured categories first, as catalog does. */
function checkTags(p: Data['projects'][number], body: Asked<'/v1/projects/{id}', 'PATCH'>) {
	const { categories = p.categories, disclosures = [] } = body;
	const featured = (body.featured_categories ?? p.featured_categories).filter(
		(id) => body.featured_categories || categories.includes(id)
	);
	check(categories.every(listedTag('category')), 'invalid_categories', 'there is no such category');
	check(
		featured.length <= 3 && featured.every((id) => categories.includes(id)),
		'invalid_featured',
		"feature at most 3 of the project's categories"
	);
	check(
		disclosures.every((d) => listedTag('disclosure')(d.id)),
		'invalid_disclosures',
		'there is no such disclosure'
	);
	if (body.categories) body.categories = [...featured, ...categories.filter((id) => !featured.includes(id))];
	body.featured_categories = featured;
}
const authors = (p: Data['projects'][number]) =>
	p.members
		.filter((m) => m.accepted && m.role !== 'viewer')
		.sort((a, b) => ranks.indexOf(b.role) - ranks.indexOf(a.role))
		.map((m) => m.user_id);
on('GET', '/v1/projects/{slug}', (call) => {
	const found = project(call);
	return { ...shown(found, call.viewer), authors: authors(found) };
});
on('GET', '/v1/projects', ({ query, viewer }) => {
	const inList = (p: Data['projects'][number]) => ({ ...shown(p, viewer), authors: authors(p) });
	const ids = query.getAll('id');
	if (ids.length) {
		check(ids.length <= 100, 'invalid_id', 'at most 100 ids');
		const open = db.projects.filter(
			(p) => ids.includes(p.id) && (p.visibility === 'public' || p.visibility === 'unlisted')
		);
		return { items: open.map(inList), next_cursor: null };
	}
	const [type, member] = [query.get('type'), query.get('member')];
	const [organization, target] = [query.get('organization'), query.get('depends_on')];
	const uses = (id: string) =>
		db.versions.some(
			(v) =>
				v.project_id === id &&
				v.status === 'published' &&
				v.dependencies.some((d) => d.project_id === target && d.kind !== 'incompatible')
		);
	const open = db.projects.filter(
		(p) =>
			p.visibility === 'public' &&
			(!type || p.type === type) &&
			(!member || roleOf(p, { id: member }) !== undefined) &&
			(!organization || p.organization?.id === organization) &&
			(!target || uses(p.id))
	);
	if (query.get('sort') !== 'trending')
		return page(open.sort((a, b) => b.updated_at.localeCompare(a.updated_at)).map(inList), query);
	const items = open
		.filter((p) => p.week)
		.sort((a, b) => b.week - a.week)
		.slice(0, Number(query.get('limit') ?? 20));
	return { items: items.map((p) => ({ ...inList(p), downloads_week: p.week })), next_cursor: null };
});
function createProject(owner: Data['users'][number], body: Asked<'/v1/projects', 'POST'>, copied = false) {
	const { type, slug, title, summary, license = '', body_md = '', organization_id } = body;
	const home = organization_id ? db.organizations.find((o) => o.id === organization_id) : null;
	check(home !== undefined, 'not_found', 'no such resource', 404);
	const role = home?.members.find((m) => m.user_id === owner.id && m.accepted)?.role;
	check(!home || role === 'owner' || role === 'maintainer', 'forbidden', 'not allowed', 403);
	check(/^[a-z0-9-]{3,64}$/.test(slug), 'invalid_slug', 'slug must be 3 to 64 of a-z, 0-9 and -');
	checkProject({ title, summary: summary ?? '', license, body_md });
	check(!db.projects.some((p) => p.slug === slug), 'slug_taken', undefined, 409);
	check(copied || !atModrinth.some((p) => p.slug === slug), 'slug_at_modrinth', undefined, 409);
	const made: Data['projects'][number] = {
		...{ id: newId(), type, slug, title, summary: summary ?? '', license, body_md, visibility: 'draft' },
		...{ categories: [], featured_categories: [], disclosures: [], organization: home },
		...{ icon: '', gallery: [], downloads: 0, week: 0, created_at: now(), updated_at: now() },
		members: [{ user_id: owner.id, role: 'owner', share_bps: 10_000, accepted: true }]
	};
	db.projects.unshift(made);
	return shown(made, owner);
}
on('POST', '/v1/projects', (call) => createProject(call.user(), call.body));
on('PATCH', '/v1/projects/{id}', (call) => {
	const found = project(call, 'maintainer');
	const { visibility } = call.body;
	checkProject(call.body);
	if (visibility) {
		check(found.visibility !== 'hidden', 'hidden', 'moderators have hidden this project', 409);
		const ready = db.versions.some((v) => v.project_id === found.id && v.status === 'published');
		check(visibility === 'draft' || ready, 'no_published_version', undefined, 409);
	}
	checkTags(found, call.body);
	Object.assign(found, call.body, { updated_at: now() });
	return shown(found, call.viewer);
});
on('DELETE', '/v1/projects/{id}', (call) => {
	const found = project(call, 'owner');
	check(found.visibility !== 'hidden', 'project_hidden', undefined, 409);
	db.projects = db.projects.filter((p) => p !== found);
	db.versions = db.versions.filter((v) => v.project_id !== found.id);
	db.items = db.items.filter((i) => i.project_id !== found.id);
	db.appeals = db.appeals.filter((a) => a.project_id !== found.id);
});
on('GET', '/v1/me/projects', (call) => {
	const user = call.user();
	const mine = db.projects.filter((p) => roleOf(p, user));
	return page(
		mine.map((p) => shown(p, user)),
		call.query
	);
});
const atModrinth = [
	{ id: 'AABBCCDD', slug: 'lantern-paths', title: 'Lantern Paths', type: 'mod' as const },
	{ id: 'EEFFGGHH', slug: 'quiet-rain', title: 'Quiet Rain', type: 'resourcepack' as const }
].map((p, i) => ({
	...{ ...p, summary: 'A project that exists in this demo only.', copied_to: '' },
	icon_url: `https://example.com/${p.slug}.png`,
	picture_url: i ? '' : `https://example.com/${p.slug}-scene.png`,
	...{
		loaders: i ? ['vanilla'] : ['fabric', 'quilt'],
		categories: i ? ['realistic'] : ['adventure', 'mobs']
	},
	...{ downloads: 48_213 - i * 41_002, followers: 312 - i * 268, updated_at: now() }
}));
// Skins that are at MineSkin in production; here a few of the free ones stand for them.
on('GET', '/v1/content/skins', (call) => {
	const q = (call.query.get('q') ?? '').toLowerCase();
	const items = free.filter((s) => s.name.toLowerCase().includes(q)).slice(0, 12);
	return { items: items.map(({ name, png }) => ({ name, png })), next: '' };
});

// Only the launcher asks for projects of other sites, and this data has none.
on('GET', '/v1/content/{source}/projects/{id}', () => {
	throw new Refusal(404, 'not_found');
});

// For the builder of modpacks: one release of each, for whatever is asked.
on('GET', '/v1/content/{source}/projects/{id}/versions', (call) => {
	const id = call.ids.at(-1)!;
	const game = call.query.get('game_version') ?? '1.21.4';
	const file = {
		filename: `${id}.jar`,
		url: `https://cdn.modrinth.com/${id}.jar`,
		size_bytes: 1,
		sha512: 'a',
		sha1: 'b'
	};
	return {
		items: [
			{
				...{ id, project_id: id, version_number: `1.0.0 for ${game}`, channel: 'release' },
				loaders: ['fabric', 'quilt', 'neoforge', 'forge'],
				dependencies: [],
				files: [file]
			}
		]
	};
});
let webhook = '';
on('GET', '/v1/me/webhook', (call) => {
	call.user();
	return { url: webhook };
});
on('PUT', '/v1/me/webhook', (call) => {
	call.user();
	webhook = (call.body as { url: string }).url;
});
on('DELETE', '/v1/me/webhook', (call) => {
	call.user();
	webhook = '';
});
// A month that was mostly well, with a bad day here and there.
const month = (bad: number) =>
	Array.from({ length: 30 }, (_, i) => ({
		day: new Date(Date.now() - (29 - i) * 86_400_000).toISOString().slice(0, 10),
		checks: 1440,
		up: i === bad ? 1300 : 1440
	}));
on('GET', '/v1/status', () => ({
	relays: [
		{ country: 'ID', online: true, reaches: 1, latency_ms: 182, days: month(-1) },
		{ country: 'DE', online: true, reaches: 1, latency_ms: 182, days: month(20) },
		{ country: 'DE', online: false, reaches: 0, latency_ms: 0, days: month(29) }
	],
	links: [['DE', 'ID']],
	parts: [
		{ part: 'catalog', days: month(-1) },
		{ part: 'search', days: month(12) },
		{ part: 'fleet', days: month(-1).slice(20) }
	]
}));
on('GET', '/v1/loaders/{id}/games', () => ({ items: ['1.21.4', '1.21.1', '1.20.1'], next_cursor: null }));
on('GET', '/v1/loaders/{id}/build', () => ({ build: '0.16.9' }));

on('GET', '/v1/me/modrinth/projects', (call) => {
	call.user();
	return { items: atModrinth };
});
on('POST', '/v1/me/modrinth/projects/{modrinth_id}/copy', (call) => {
	const from = atModrinth.find((p) => p.id === call.ids[0]);
	check(from, 'not_found', 'no such resource', 404);
	check(!from.copied_to, 'already_copied', 'this project was copied before', 409);
	const project = createProject(call.user(), { ...from, slug: call.body.slug, license: 'MIT' }, true);
	from.copied_to = project.slug;
	return { project, versions: 0, left_out: 0, unknown_game_versions: [] };
});
on('GET', '/v1/me/invitations', (call) => {
	const { id } = call.user();
	const items = db.projects.flatMap((p) =>
		p.members
			.filter((m) => m.user_id === id && !m.accepted)
			.map(({ role }) => ({ project_id: p.id, slug: p.slug, title: p.title, role }))
	);
	return { items, next_cursor: null };
});
on('POST', '/v1/projects/{id}/members/accept', (call) => {
	const invited = project(call).members.find((m) => m.user_id === call.user().id);
	if (!invited) throw missing();
	invited.accepted = true;
});
on('GET', '/v1/projects/{id}/members', (call) => page(project(call, 'owner').members, call.query));
on('PUT', '/v1/projects/{id}/members', (call) => {
	const found = project(call, 'owner');
	const before = found.members;
	const members = call.body.members.map((m) => {
		const accepted = before.find((b) => b.user_id === m.user_id)?.accepted ?? false;
		return { ...m, accepted };
	});
	check(totalShare(members) === 10_000, 'invalid_shares');
	check(
		members.every((m) => m.accepted || !m.share_bps),
		'invalid_members',
		'a share can only go to somebody who accepted the invitation'
	);
	const owned = members.some((m) => m.role === 'owner' && m.accepted);
	check(owned, 'invalid_members', 'a project needs an owner who accepted');
	found.members = members;
	return { items: members, next_cursor: null };
});
on('DELETE', '/v1/projects/{id}/members/{user_id}', (call) => {
	const found = project(call);
	const leaving = found.members.find((m) => m.user_id === call.ids[1]);
	if (!leaving) throw missing();
	if (leaving.user_id !== call.user().id) project(call, 'owner');
	const heir = found.members.find((m) => m !== leaving && m.role === 'owner' && m.accepted);
	check(heir, 'last_owner', 'a project needs an owner', 409);
	heir.share_bps += leaving.share_bps;
	found.members = found.members.filter((m) => m !== leaving);
});
on('GET', '/v1/projects/{id}/stats', (call) => {
	const found = project(call, 'viewer');
	const quiet = !db.versions.some((v) => v.project_id === found.id && v.status === 'published');
	const items = Array.from({ length: quiet ? 0 : 30 }, (_, n) => {
		const day = new Date(Date.now() - (n + 1) * 86_400_000).toISOString().slice(0, 10);
		const views = Math.round(60 + 30 * Math.sin(n / 2) + ((n * 37) % 23));
		return { day, views, downloads: Math.round(views / 3) };
	});
	const sum = (key: 'views' | 'downloads') => items.reduce((total, d) => total + d[key], 0);
	return { items, totals: { views: sum('views'), downloads: sum('downloads') }, next_cursor: null };
});

// Search

function found(p: Data['projects'][number]): Schemas['searchResults']['items'][number] {
	const published = db.versions.filter((v) => v.project_id === p.id && v.status === 'published');
	const all = (key: 'game_versions' | 'loaders') => [...new Set(published.flatMap((v) => v[key]))];
	const { id, slug, type, title, summary, icon, categories, downloads, updated_at } = p;
	return {
		...{ id, slug, type, title, summary, icon, categories, downloads, updated_at },
		...{ game_versions: all('game_versions'), loaders: all('loaders') },
		sides: [...new Set(published.map((v) => v.side))]
	};
}
const listed = () => db.projects.filter((p) => p.visibility === 'public').map(found);
on('GET', '/v1/search', ({ query }) => {
	const is = (name: string) => query.get(name) ?? '';
	const given = (name: string) => query.getAll(name).filter(Boolean);
	const any = (asked: string[], has: string[]) => !asked.length || asked.some((v) => has.includes(v));
	check(
		query.getAll('game_version').every((v) => /^[\w.-]{0,32}$/.test(v)),
		'invalid_game_version',
		'not a game version, or more than 100'
	);
	const words = is('q').toLowerCase().split(/\W+/).filter(Boolean);
	const score = (i: ReturnType<typeof found>) =>
		words.filter((word) => `${i.title} ${i.summary}`.toLowerCase().includes(word)).length;
	type Item = ReturnType<typeof found>;
	const lists = [given('category'), ...given('categories').map((list) => list.split(','))];
	const needs = (i: Item) =>
		db.versions
			.filter((v) => v.project_id === i.id && v.status === 'published')
			.flatMap((v) => v.dependencies.flatMap((d) => (d.kind !== 'incompatible' && d.project_id) || []));
	const tests: Record<string, (i: Item) => boolean> = {
		q: (i) => !words.length || score(i) > 0,
		type: (i) => !is('type') || i.type === is('type'),
		game_version: (i) => any(given('game_version'), i.game_versions),
		loader: (i) => any(given('loader'), i.loaders),
		side: (i) => any(given('side'), i.sides),
		not: (i) =>
			!given('not_loader').some((v) => i.loaders.includes(v)) &&
			!given('not_category').some((v) => i.categories.includes(v)),
		depends_on: (i) => any(given('depends_on'), needs(i)),
		...Object.fromEntries(lists.map((list, n) => [`category ${n}`, (i: Item) => any(list, i.categories)]))
	};
	const fits = (except?: string) =>
		listed().filter((i) => Object.entries(tests).every(([name, test]) => name === except || test(i)));
	const items = fits();
	const count = (from: Item[], of: (i: Item) => string[]) => {
		const counts: Record<string, number> = {};
		for (const value of from.flatMap(of)) counts[value] = (counts[value] ?? 0) + 1;
		return counts;
	};
	const facets = is('facets') === 'true' &&
		(!words.length || is('sort')) && {
			loader: count(fits('loader'), (i) => i.loaders),
			game_version: count(fits('game_version'), (i) => i.game_versions),
			side: count(fits('side'), (i) => i.sides),
			category: lists.map((_, n) => count(n ? fits(`category ${n}`) : items, (i) => i.categories))
		};
	if (is('sort') === 'downloads') items.sort((a, b) => b.downloads - a.downloads);
	else if (is('sort') === 'updated' || !words.length)
		items.sort((a, b) => b.updated_at.localeCompare(a.updated_at));
	else items.sort((a, b) => score(b) - score(a));
	const [number, limit] = [query.get('page'), Number(query.get('limit') ?? 20)];
	if (number === null) return { ...page(items, query), total: items.length, ...(facets && { facets }) };
	check(/^[1-9]\d*$/.test(number) && Number(number) * limit <= 1000, 'invalid_page');
	const from = (Number(number) - 1) * limit;
	return { items: items.slice(from, from + limit), next_cursor: null, total: items.length };
});
on('GET', '/v1/projects/{id}/similar', (call) => {
	const { id, type } = project(call);
	const others = listed().filter((i) => i.id !== id);
	return page(
		[...others.filter((i) => i.type === type), ...others.filter((i) => i.type !== type)],
		call.query
	);
});

// Versions and files

on('GET', '/v1/projects/{id}/versions', (call) => {
	const { id, members } = project(call);
	const all = isStaff(call.viewer) || members.some((m) => m.user_id === call.viewer?.id && m.accepted);
	return page(
		db.versions.filter((v) => v.project_id === id && (all || v.status === 'published')),
		call.query
	);
});
on('POST', '/v1/projects/{id}/versions', (call) => {
	const { id: project_id } = project(call, 'uploader');
	const { version_number, channel = 'release', side = 'both', changelog_md = '' } = call.body;
	const { loaders, game_versions, dependencies = [] } = call.body;
	check(/^[A-Za-z0-9][\w.+-]{0,63}$/.test(version_number), 'invalid_version_number');
	check(loaders?.length && loaders.every(listedTag('loader')), 'invalid_loaders', 'name 1 to 20 loaders');
	check(
		game_versions?.length && game_versions.every(listedTag('game_version')),
		'invalid_game_versions',
		'name 1 to 100 game versions'
	);
	const taken = db.versions.some((v) => v.project_id === project_id && v.version_number === version_number);
	check(!taken, 'version_exists', 'this project already has that version number', 409);
	const made: Schemas['version'] = {
		...{ id: newId(), project_id, version_number, channel, side, changelog_md, loaders, game_versions },
		...{ status: 'draft', published_at: null, files: [] },
		dependencies: dependencies.map((d) => {
			const target = project(call, undefined, d.project_id);
			return { ...d, kind: d.kind ?? 'required', project_slug: target.slug, project_title: target.title };
		})
	};
	db.versions.unshift(made);
	return made;
});
function begin(call: Pick<Call, 'origin'>, upload: Data['uploads'] extends Map<string, infer U> ? U : never) {
	const id = newId();
	db.uploads.set(id, upload);
	const expires_at = new Date(Date.now() + 3_600_000).toISOString();
	return { id, url: `${call.origin}/uploads/${id}`, headers: {}, expires_at };
}
on('POST', '/v1/versions/{id}/uploads', (call) => {
	const { filename, primary = false } = call.body;
	const target = version(call.ids[0]);
	project(call, 'uploader', target.project_id);
	check(target.status === 'draft', 'not_draft', 'the version was submitted already', 409);
	check(
		/\.(jar|zip|mrpack)$/i.test(filename),
		'invalid_filename',
		'the name must end in .jar, .zip or .mrpack'
	);
	return begin(call, { target: target.id, kind: 'file', filename, primary });
});
on('POST', '/v1/projects/{id}/uploads', (call) => {
	const { filename, purpose } = call.body;
	return begin(call, { target: project(call, 'maintainer').id, kind: purpose, filename, primary: false });
});
on('POST', '/v1/uploads/{id}/complete', (call) => {
	const upload = db.uploads.get(call.ids[0]!);
	if (!upload) throw missing();
	check(upload.data, 'not_uploaded', undefined, 409);
	const { data, target, kind, filename, primary } = upload;
	const sha512 = hash(data);
	db.blobs.set(sha512, data);
	db.uploads.delete(call.ids[0]!);
	const size_bytes = data.length;
	if (kind === 'file')
		version(target).files.push({
			sha512,
			filename,
			size_bytes,
			is_primary: primary || !version(target).files.length,
			verdict: 'pending'
		});
	else if (kind === 'organization') organization(call, 'maintainer', target).icon = sha512;
	else {
		const found = project(call, 'maintainer', target);
		if (kind === 'icon') found.icon = sha512;
		else if (!found.gallery.includes(sha512)) found.gallery.push(sha512);
	}
	return { id: call.ids[0]!, status: 'stored', sha512, size_bytes };
});
on('DELETE', '/v1/projects/{id}/images/{sha512}', (call) => {
	const found = project(call, 'maintainer');
	if (found.icon === call.ids[1]) found.icon = '';
	found.gallery = found.gallery.filter((sha) => sha !== call.ids[1]);
});
on('POST', '/v1/versions/{id}/submit', (call) => {
	const sent = version(call.ids[0]);
	const { id: project_id } = project(call, 'uploader', sent.project_id);
	check(sent.status === 'draft' && sent.files.length, 'not_ready', 'add a file first', 409);
	sent.status = 'scanning';
	const by = call.user().id;
	// Long enough to see the page of a running scan.
	setTimeout(
		() => {
			for (const file of sent.files) file.verdict = 'clean';
			const target = project(call, undefined, project_id);
			if (approved(target)) settle(target, sent, 'approved');
			else {
				sent.status = 'in_review';
				queueProject(project_id, by);
			}
			announce();
		},
		process.env.NODE_ENV === 'test' ? 5 : 4000
	).unref();
	return { ...sent };
});

// The lists administrators manage

on('GET', '/v1/tags', () => {
	const items = db.tags.toSorted(
		(a, b) => a.kind.localeCompare(b.kind) || a.position - b.position || a.name.localeCompare(b.name)
	);
	return { items, next_cursor: null };
});
function checkTag(tag: Schemas['tag'], was?: Schemas['tag']) {
	const id = tag.kind === 'game_version' ? /^[A-Za-z0-9][\w.-]{0,31}$/ : /^[a-z0-9][a-z0-9-]{0,31}$/;
	check(id.test(tag.id), 'invalid_id', 'the id must be 1 to 32 small letters, digits and hyphens');
	check(tag.name.length >= 1 && tag.name.length <= 50, 'invalid_name', 'name must be 1 to 50 characters');
	check(tag.position <= 10_000, 'invalid_position', 'position must be 0 to 10000');
	check(
		!tag.icon || /^<svg [^>]*viewBox/.test(tag.icon),
		'invalid_icon',
		'the icon must be an SVG of plain shapes with a viewBox, at most 32 KiB'
	);
	// Catalog rebuilds the icon from its shapes; here only an administrator of the sample data sees it.
	check(!/<script|on\w+=/i.test(tag.icon), 'invalid_icon');
	const taken = db.tags.some((t) => t !== was && t.kind === tag.kind && t.id === tag.id);
	check(!taken, 'tag_exists', 'the list already has this id', 409);
	return tag;
}
on('POST', '/v1/tags', (call) => {
	staff(call, 'admin');
	const { kind, id, name, heading = '', description = '', icon = '', types = [], position = 0 } = call.body;
	const made = checkTag({ kind, id, name, heading, description, icon, types, position });
	db.tags.push(made);
	return made;
});
function tag(ids: string[]) {
	const found = db.tags.find((t) => t.kind === ids[0] && t.id === ids[1]);
	if (!found) throw missing();
	return found;
}
on('PATCH', '/v1/tags/{kind}/{tag_id}', (call) => {
	staff(call, 'admin');
	const found = tag(call.ids);
	const from = found.id;
	Object.assign(found, checkTag({ ...found, ...call.body }, found));
	const follow = (ids: string[]) => ids.map((id) => (id === from ? found.id : id));
	const { kind } = found;
	for (const v of db.versions) {
		if (kind === 'loader') v.loaders = follow(v.loaders);
		if (kind === 'game_version') v.game_versions = follow(v.game_versions);
	}
	for (const p of db.projects) {
		if (kind === 'category')
			[p.categories, p.featured_categories] = [follow(p.categories), follow(p.featured_categories)];
		if (kind === 'disclosure') for (const d of p.disclosures) if (d.id === from) d.id = found.id;
	}
	return found;
});
on('DELETE', '/v1/tags/{kind}/{tag_id}', (call) => {
	staff(call, 'admin');
	const { kind, id } = tag(call.ids);
	db.tags = db.tags.filter((t) => t.kind !== kind || t.id !== id);
	for (const p of db.projects) {
		if (kind === 'category') {
			p.categories = p.categories.filter((c) => c !== id);
			p.featured_categories = p.featured_categories.filter((c) => c !== id);
		}
		if (kind === 'disclosure') p.disclosures = p.disclosures.filter((d) => d.id !== id);
	}
});

const live = (p: Schemas['NewsPost']) => !!p.date && p.date <= now().slice(0, 10);
const isAdmin = (call: { viewer?: Data['users'][number] }) => call.viewer?.role === 'admin';
const newsList = (posts: Schemas['NewsPost'][]) => ({
	items: posts.map((p) => ({ ...p, body: undefined })),
	next_cursor: null
});
function newsPost(id = '') {
	const found = db.news.find((p) => p.id === id);
	if (!found) throw missing();
	return found;
}
on('GET', '/v1/news', () => newsList(db.news.filter(live)));
on('GET', '/v1/news/{slug}', (call) => {
	const found = db.news.find((p) => p.slug === call.ids[0] && (live(p) || isAdmin(call)));
	if (!found) throw missing();
	return found;
});
on('GET', '/v1/admin/news', (call) => {
	staff(call, 'admin');
	return newsList(db.news);
});
on('POST', '/v1/admin/news', (call) => {
	staff(call, 'admin');
	const slug =
		call.body.title
			.toLowerCase()
			.replace(/[^a-z0-9]+/g, '-')
			.replace(/^-|-$/g, '') || 'post';
	const made = { ...call.body, id: newId(), slug, banner: '' };
	db.news.unshift(made);
	return made;
});
on('PUT', '/v1/admin/news/{id}', (call) => {
	staff(call, 'admin');
	return Object.assign(newsPost(call.ids[0]), call.body);
});
on('DELETE', '/v1/admin/news/{id}', (call) => {
	staff(call, 'admin');
	const { id } = newsPost(call.ids[0]);
	db.news = db.news.filter((p) => p.id !== id);
});
on('PUT', '/v1/admin/news/{id}/banner', (call) => {
	staff(call, 'admin');
	const post = newsPost(call.ids[0]);
	const data = call.body as unknown as Uint8Array;
	db.blobs.set(hash(data), data);
	post.banner = `/v1/news/${post.slug}/banner?v=${hash(data)}`;
	return post;
});

type Period = Schemas['seasonPeriod'];
const holds = ({ starts, ends }: Period, day: string) =>
	starts <= ends ? starts <= day && day <= ends : day >= starts || day <= ends;
const rank = (season: string) =>
	['lunar', 'halloween', 'newyear', 'earth', 'minecraft', 'anniversary'].includes(season)
		? 2
		: season === 'ramadan'
			? 1
			: 0;
const season = () => {
	const { chosen, scheduled, periods } = db.season;
	const today = now().slice(5, 10);
	const on = periods.filter((p) => holds(p, today));
	const due = [...on].sort((a, b) => rank(b.season) - rank(a.season))[0]?.season ?? 'none';
	return { ...db.season, season: scheduled ? due : chosen };
};
on('GET', '/v1/season', season);
on('PATCH', '/v1/season', (call) => {
	staff(call, 'admin');
	const { chosen = 'none', periods = [] } = call.body;
	check(
		[
			'none',
			'snow',
			'lunar',
			'spring',
			'summer',
			'autumn',
			'halloween',
			'newyear',
			'ramadan',
			'earth',
			'minecraft',
			'anniversary'
		].includes(chosen),
		'invalid_season'
	);
	periods.forEach((p, n) => {
		for (const day of [p.starts, p.ends])
			check(
				/^\d\d-\d\d$/.test(day) && new Date(`2024-${day}T00:00Z`).toJSON()?.slice(5, 10) === day,
				'invalid_period',
				`write the first and the last day of ${p.season} as a month and a day that exist`
			);
		for (const q of periods.slice(0, n))
			check(
				rank(p.season) !== rank(q.season) || (!holds(p, q.starts) && !holds(q, p.starts)),
				'invalid_period',
				`the periods of ${q.season} and ${p.season} overlap`
			);
	});
	Object.assign(db.season, call.body);
	return season();
});

// Organizations

/** The organization, if the caller's role in it is at least `need`. */
function organization(call: Pick<Call, 'viewer' | 'ids' | 'user'>, need?: Role, key = call.ids[0]) {
	const found = db.organizations.find((o) => o.id === key || o.slug === key);
	if (!found) throw missing();
	if (!need) return found;
	const { id } = call.user();
	const role = found.members.find((m) => m.user_id === id && m.accepted)?.role;
	check(role && ranks.indexOf(role) >= ranks.indexOf(need), 'forbidden', 'your role is too low', 403);
	return found;
}
const face = ({ id, slug, name, summary, icon, created_at }: Organization) => ({
	...{ id, slug, name, summary, icon, created_at }
});
function checkOrganization({ name, summary }: { name: string; summary: string }) {
	check(name.length >= 1 && name.length <= 64, 'invalid_name', 'name must be 1 to 64 characters');
	check(summary.length <= 300, 'invalid_summary', 'summary must be at most 300 characters');
}
const keepOwner = (members: Organization['members']) =>
	check(
		members.some((m) => m.role === 'owner' && m.accepted),
		'last_owner',
		'make someone else an owner first',
		409
	);
on('POST', '/v1/organizations', (call) => {
	const { slug, name, summary = '' } = call.body;
	const { id } = call.user();
	const good = /^[a-z0-9-]{3,64}$/.test(slug) && slug !== 'new';
	check(good, 'invalid_slug', 'slug must be 3 to 64 of a-z, 0-9 and -');
	checkOrganization({ name, summary });
	check(!db.organizations.some((o) => o.slug === slug), 'slug_taken', undefined, 409);
	const made: Organization = {
		...{ id: newId(), slug, name, summary, icon: '', created_at: now() },
		members: [{ user_id: id, role: 'owner', accepted: true }]
	};
	db.organizations.push(made);
	return face(made);
});
on('GET', '/v1/organizations/{slug}', (call) => {
	const found = organization(call);
	const role = found.members.find((m) => m.user_id === call.viewer?.id && m.accepted)?.role;
	const members = found.members.filter((m) => m.accepted || role === 'owner');
	return { ...face(found), members, ...(role && { member_role: role }) };
});
on('PATCH', '/v1/organizations/{id}', (call) => {
	const found = organization(call, 'maintainer');
	checkOrganization({ ...found, ...call.body });
	Object.assign(found, call.body);
	return face(found);
});
on('DELETE', '/v1/organizations/{id}', (call) => {
	const found = organization(call, isStaff(call.viewer) ? undefined : 'owner');
	for (const p of db.projects) if (p.organization === found) p.organization = null;
	db.organizations = db.organizations.filter((o) => o !== found);
});
on('POST', '/v1/organizations/{id}/uploads', (call) =>
	begin(call, {
		...{ target: organization(call, 'maintainer').id, kind: 'organization' },
		...{ filename: call.body.filename, primary: false }
	})
);
on('PUT', '/v1/organizations/{id}/members', (call) => {
	const found = organization(call, 'owner');
	const members = call.body.members.map(({ user_id, role }) => ({
		...{ user_id, role },
		accepted: found.members.find((m) => m.user_id === user_id)?.accepted ?? false
	}));
	keepOwner(members);
	found.members = members;
	return { items: members, next_cursor: null };
});
on('POST', '/v1/organizations/{id}/members/accept', (call) => {
	const invited = organization(call).members.find((m) => m.user_id === call.user().id);
	if (!invited) throw missing();
	invited.accepted = true;
});
on('DELETE', '/v1/organizations/{id}/members/{user_id}', (call) => {
	const found = organization(call, call.ids[1] === call.user().id ? undefined : 'owner');
	const members = found.members.filter((m) => m.user_id !== call.ids[1]);
	if (members.length === found.members.length) throw missing();
	keepOwner(members);
	found.members = members;
});
on('PUT', '/v1/organizations/{id}/projects/{project_id}', (call) => {
	const found = organization(call, 'maintainer');
	const brought = project(call, 'owner', call.ids[1]);
	check(
		!brought.organization || brought.organization === found,
		'in_organization',
		'the project belongs to another organization',
		409
	);
	brought.organization = found;
});
on('DELETE', '/v1/organizations/{id}/projects/{project_id}', (call) => {
	project(call, 'owner', call.ids[1]).organization = null;
});
on('GET', '/v1/me/organizations', (call) => {
	const { id } = call.user();
	const items = db.organizations.flatMap((o) =>
		o.members.filter((m) => m.user_id === id).map(({ role, accepted }) => ({ ...face(o), role, accepted }))
	);
	return { items, next_cursor: null };
});

// Community

on('GET', '/v1/projects/{id}/follow', (call) => ({
	following: db.follows.has(`${call.user().id} ${project(call).id}`)
}));
on('PUT', '/v1/projects/{id}/follow', (call) => {
	db.follows.add(`${call.user().id} ${project(call).id}`);
});
on('DELETE', '/v1/projects/{id}/follow', (call) => {
	db.follows.delete(`${call.user().id} ${project(call).id}`);
});
on('GET', '/v1/me/follows', (call) => {
	const { id } = call.user();
	const mine = [...db.follows].filter((f) => f.startsWith(`${id} `));
	return page(
		mine.map((f) => ({ project_id: f.split(' ')[1]!, followed_at: now() })),
		call.query
	);
});
on('GET', '/v1/followers', ({ query }) => {
	const asked = [...new Set(query.getAll('project'))];
	check(asked.length && asked.length <= 100, 'invalid_project', 'name 1 to 100 projects');
	const of = (id: string) => [...db.follows].filter((f) => f.endsWith(` ${id}`)).length;
	return { items: asked.map((id) => ({ project_id: id, followers: of(id) })), next_cursor: null };
});

const shownLog = ({ id, title, created_at, expires_at }: Data['logs'][number]) => ({
	...{ id, title, created_at, expires_at }
});
const log = (call: Pick<Call, 'ids'>) => {
	const found = db.logs.find((l) => l.id === call.ids[0]);
	if (!found) throw missing();
	return found;
};
on('POST', '/v1/logs', (call) => {
	const { title = '', text = '' } = call.body;
	const owner_id = call.user().id;
	check(
		title.trim() && title.length <= 100,
		'invalid_title',
		'title must be 1 to 100 characters on one line'
	);
	check(text.trim(), 'invalid_text', 'the log is empty');
	const expires_at = new Date(Date.now() + 91 * 86_400_000).toISOString();
	const made = { id: newId(), owner_id, title, text, created_at: now(), expires_at };
	db.logs.unshift(made);
	return shownLog(made);
});
on('GET', '/v1/logs/{id}', (call) => {
	const found = log(call);
	return { ...shownLog(found), text: found.text, mine: found.owner_id === call.viewer?.id };
});
on('DELETE', '/v1/logs/{id}', (call) => {
	const { id } = log(call);
	call.user();
	db.logs = db.logs.filter((l) => l.id !== id);
});
on('GET', '/v1/me/logs', (call) => {
	const { id } = call.user();
	return { items: db.logs.filter((l) => l.owner_id === id).map(shownLog), next_cursor: null };
});

const shownCollection = ({ inside, ...c }: Data['collections'][number]) => ({
	...c,
	projects: inside.length
});
/** One that the caller may see; to change it, it has to be theirs. */
function collection(call: Pick<Call, 'viewer' | 'ids'>, change = false) {
	const found = db.collections.find((c) => c.id === call.ids[0]);
	const own = found?.owner_id === call.viewer?.id;
	if (!found || (!own && found.visibility === 'private')) throw missing();
	check(own || !change, 'forbidden', 'your role does not allow this', 403);
	return found;
}
type CollectionFields = { name?: string; description?: string; visibility?: string };
function checkCollection({ name = '', description = '' }: CollectionFields) {
	check(name.trim() && name.length <= 64, 'invalid_name', 'name must be 1 to 64 characters on one line');
	check(description.length <= 300, 'invalid_description', 'description must be at most 300 characters');
}
on('GET', '/v1/collections', ({ query, viewer }) => {
	const [owner, project] = [query.get('owner'), query.get('project')];
	const items = db.collections
		.filter((c) => c.owner_id === owner && (c.visibility === 'public' || owner === viewer?.id))
		.sort((a, b) => b.updated_at.localeCompare(a.updated_at))
		.map((c) => ({ ...shownCollection(c), ...(project && { has_project: c.inside.includes(project) }) }));
	return { items, next_cursor: null };
});
on('POST', '/v1/collections', (call) => {
	const { name, description = '', visibility = 'private' } = call.body;
	checkCollection(call.body);
	const made = {
		...{ id: newId(), owner_id: call.user().id, name: name.trim(), description: description.trim() },
		...{ visibility, created_at: now(), updated_at: now(), inside: [] }
	};
	db.collections.push(made);
	return shownCollection(made);
});
on('GET', '/v1/collections/{id}', (call) => {
	const found = collection(call);
	return { ...shownCollection(found), project_ids: found.inside };
});
on('PATCH', '/v1/collections/{id}', (call) => {
	call.user();
	const found = collection(call, true);
	checkCollection({ ...found, ...call.body });
	Object.assign(found, call.body, { updated_at: now() });
	return shownCollection(found);
});
on('DELETE', '/v1/collections/{id}', (call) => {
	const found = collection(call, !isStaff(call.user()));
	db.collections = db.collections.filter((c) => c !== found);
});
on('PUT', '/v1/collections/{id}/projects/{project_id}', (call) => {
	call.user();
	const found = collection(call, true);
	const { id } = project(call, undefined, call.ids[1]);
	if (!found.inside.includes(id)) found.inside.unshift(id);
	found.updated_at = now();
});
on('DELETE', '/v1/collections/{id}/projects/{project_id}', (call) => {
	call.user();
	const found = collection(call, true);
	found.inside = found.inside.filter((id) => id !== call.ids[1]);
	found.updated_at = now();
});
on('GET', '/v1/projects/{id}/comments', (call) => {
	const { id } = project(call);
	return page(
		db.comments.filter((c) => c.project_id === id),
		call.query
	);
});
on('POST', '/v1/projects/{id}/comments', (call) => {
	const { body_md } = call.body;
	const [found, author] = [project(call), call.user()];
	check(body_md && body_md.length <= 10_000, 'invalid_body', 'write something first');
	const made = {
		...{ id: newId(), project_id: found.id, author_id: author.id, author_name: author.display_name },
		...{ body_md, created_at: now() }
	};
	db.comments.unshift(made);
	const others = team(found).filter((id) => id !== author.id);
	const link = `/projects/${found.slug}/comments`;
	tell(others, 'comment', `${author.display_name} commented on ${found.title}`, link);
	return made;
});
on('DELETE', '/v1/comments/{id}', (call) => {
	call.user();
	db.comments = db.comments.filter((c) => c.id !== call.ids[0]);
});

// Moderation

/** Puts a project before the moderators with the newest version that waits, or takes it back without one. */
function queueProject(project_id: string, submitted_by: string) {
	const [tested, ...others] = db.versions.filter(
		(v) => v.project_id === project_id && v.status === 'in_review'
	);
	const was = db.items.find((i) => i.kind === 'project' && i.project_id === project_id);
	db.items = db.items.filter((i) => i !== was);
	if (!tested) return;
	db.items.push({
		...{ id: was?.id ?? newId(), kind: 'project', project_id, version_id: tested.id, submitted_by },
		...{ files: tested.files, status: 'open', outcome: null, findings: {}, report: null, diff: null },
		...{ created_at: now(), others: others.map((v) => ({ version_id: v.id, files: v.files, findings: {} })) }
	});
}
on('GET', '/v1/moderation/summary', (call) => {
	staff(call);
	const open = (kind: string) => db.items.filter((i) => i.status === 'open' && i.kind === kind).length;
	const [projects, versions, reports] = [open('project'), open('version'), open('report')];
	return { projects, versions, reports, appeals: db.appeals.length };
});
on('GET', '/v1/moderation/queue', (call) => {
	staff(call);
	const kind = call.query.get('kind');
	return page(
		db.items.filter((i) => i.status === 'open' && (!kind || i.kind === kind)),
		call.query
	);
});
on('GET', '/v1/moderation/items/{id}', (call) => {
	staff(call);
	const item = db.items.find((i) => i.id === call.ids[0]);
	if (!item) throw missing();
	return item;
});
/** Carries a decision out and tells the team. */
function settle(
	p: Data['projects'][number],
	v: Schemas['version'] | undefined,
	to: Schemas['decision']['decision']
) {
	if (to === 'hidden') p.visibility = 'hidden';
	if (to === 'restored') p.visibility = 'public';
	if (v && to === 'rejected') v.status = 'rejected';
	if (v && to === 'approved') {
		v.status = 'published';
		v.published_at = p.updated_at = now();
		if (p.visibility === 'public')
			tell(
				[...db.follows].filter((f) => f.endsWith(` ${p.id}`)).map((f) => f.split(' ')[0]!),
				'new_version',
				`${p.title} ${v.version_number} is out`,
				`/projects/${p.slug}/versions`
			);
	}
	const about = v && to !== 'hidden' && to !== 'restored' ? v : undefined;
	const link = `/dashboard/${p.slug}${about ? `/versions/${about.id}` : ''}`;
	tell(team(p), 'decision', `${p.title}${about ? ` ${about.version_number}` : ''} was ${to}`, link);
}
on('POST', '/v1/moderation/items/{id}/decision', (call) => {
	const { id: me } = staff(call);
	const { decision: said, reason } = call.body;
	const item = db.items.find((i) => i.id === call.ids[0]);
	if (!item) throw missing();
	check(item.status === 'open', 'not_open', 'somebody decided this already', 409);
	check(item.submitted_by !== me, 'forbidden', 'this is your own', 403);
	check(reason, 'invalid_reason', 'say why');
	const target = project(call, undefined, item.project_id);
	const about = db.versions.find((v) => v.id === item.version_id);
	const words = { approve: 'approved', reject: 'rejected', return: 'returned', hide: 'hidden' } as const;
	check(item.kind === 'project' ? said !== 'reject' : said !== 'return', 'invalid_decision');
	const decision = item.kind === 'report' && said !== 'hide' ? 'dismissed' : words[said];
	Object.assign(item, { status: 'closed', outcome: decision });
	for (const report of db.reports) if (report.item_id === item.id) report.status = 'closed';
	db.decisions.unshift({
		...{ id: newId(), project_id: target.id, decision, reason },
		version_id: item.kind === 'project' ? null : item.version_id,
		...{ created_at: now(), appeal: null, appeal_reason: null }
	});
	if (item.kind === 'project') {
		const waiting = db.versions.filter((v) => v.project_id === target.id && v.status === 'in_review');
		for (const v of waiting) {
			if (decision === 'approved') Object.assign(v, { status: 'published', published_at: now() });
			if (decision === 'returned') v.status = 'draft';
		}
		if (decision === 'approved') target.visibility = 'public';
		settle(target, undefined, decision);
	} else if (decision !== 'dismissed') settle(target, about, decision);
	return undefined as never;
});
on('GET', '/v1/moderation/projects/{id}/decisions', (call) => {
	const { id } = project(call, 'maintainer');
	return page(
		db.decisions.filter((d) => d.project_id === id),
		call.query
	);
});
on('GET', '/v1/moderation/versions/{id}/decisions', (call) => {
	project(call, 'uploader', version(call.ids[0]).project_id);
	return page(
		db.decisions.filter((d) => d.version_id === call.ids[0]),
		call.query
	);
});
on('POST', '/v1/moderation/decisions/{id}/appeal', (call) => {
	const about = db.decisions.find((d) => d.id === call.ids[0]);
	if (!about) throw missing();
	const { id: project_id } = project(call, 'uploader', about.project_id);
	const { decision, version_id, reason: decision_reason } = about;
	check(
		(decision === 'rejected' || decision === 'hidden') && !about.appeal,
		'not_appealable',
		undefined,
		409
	);
	check(call.body.reason, 'invalid_reason', 'say why');
	about.appeal = 'open';
	const id = newId();
	db.appeals.unshift({
		...{
			id,
			decision_id: about.id,
			user_id: call.user().id,
			reason: call.body.reason,
			project_id,
			version_id
		},
		...{ decision, decision_reason, created_at: now() }
	});
	return { id };
});
on('GET', '/v1/moderation/appeals', (call) => {
	staff(call);
	return page(db.appeals, call.query);
});
on('POST', '/v1/moderation/appeals/{id}/decision', (call) => {
	staff(call);
	const appeal = db.appeals.find((a) => a.id === call.ids[0]);
	if (!appeal) throw missing();
	check(call.body.reason, 'invalid_reason', 'say why');
	const accepted = call.body.decision === 'accept';
	const about = db.decisions.find((d) => d.id === appeal.decision_id)!;
	Object.assign(about, { appeal: accepted ? 'accepted' : 'denied', appeal_reason: call.body.reason });
	db.appeals = db.appeals.filter((a) => a !== appeal);
	if (accepted) {
		const decision = appeal.decision === 'hidden' ? 'restored' : 'approved';
		db.decisions.unshift({
			...{ id: newId(), project_id: appeal.project_id, version_id: appeal.version_id, decision },
			...{ reason: call.body.reason, created_at: now(), appeal: null, appeal_reason: null }
		});
		const about = db.versions.find((v) => v.id === appeal.version_id);
		settle(project(call, undefined, appeal.project_id), about, decision);
	}
	return undefined as never;
});
on('POST', '/v1/reports', (call) => {
	const { project_id, version_id = null, reason } = call.body;
	const reporter = call.user();
	project(call, undefined, project_id);
	check(reason, 'invalid_reason', 'say what is wrong');
	const [id, item_id] = [newId(), newId()];
	db.items.push({
		...{ id: item_id, kind: 'report', project_id, version_id, submitted_by: reporter.id, created_at: now() },
		...{ files: [], status: 'open', outcome: null, findings: {}, others: [], diff: null, report: reason }
	});
	db.reports.unshift({
		...{ id, reporter_id: reporter.id, project_id, version_id, reason, item_id, status: 'open' },
		created_at: now()
	});
	return { id };
});
on('GET', '/v1/moderation/reports', (call) => {
	staff(call);
	return page(db.reports, call.query);
});

// Revenue

on('GET', '/v1/me/revenue', (call) => {
	const { id } = call.user();
	const mine = db.ledger.filter((l) => l.user_id === id);
	const balance_micros = mine.reduce((sum, l) => sum + l.amount_micros, 0);
	const later: Record<string, number> = {};
	for (const { period, amount_micros } of mine) {
		const date = period && availableOn(period);
		if (date > now().slice(0, 10)) later[date] = (later[date] ?? 0) + amount_micros;
	}
	const pending = Object.entries(later)
		.sort()
		.map(([date, amount_micros]) => ({ date, amount_micros }));
	const open = db.payouts.filter((p) => p.user_id === id && p.status === 'requested');
	const methods = db.methods.filter((m) => m.enabled);
	return {
		...{ balance_micros, pending, methods, payouts_enabled: methods.length > 0, currency: 'USD' },
		available_micros: balance_micros - pending.reduce((sum, p) => sum + p.amount_micros, 0),
		processing_micros: open.reduce((sum, p) => sum + p.amount_micros, 0),
		...page(mine, call.query)
	};
});
/** 60 days after the month ended. */
function availableOn(period: string) {
	const [year = 0, month = 0] = period.split('-').map(Number);
	return new Date(Date.UTC(year, month, 60)).toISOString().slice(0, 10);
}
/** Ends a withdrawal; unless it was paid, the money comes back. */
function decided(id: string, status: 'paid' | 'rejected' | 'cancelled', note: string, owner?: string) {
	const payout = db.payouts.find((p) => p.id === id && (!owner || p.user_id === owner));
	if (!payout) throw missing();
	check(payout.status === 'requested', 'already_decided', `this withdrawal is already ${payout.status}`, 409);
	Object.assign(payout, { status, note, destination: null, decided_at: now() });
	for (const l of db.ledger) if (l.payout_id === id) Object.assign(l, { status, note });
	const { user_id, amount_micros } = payout;
	const booked = db.ledger.find((l) => l.payout_id === id);
	if (booked && status !== 'paid')
		db.ledger.unshift({ ...booked, id: newId(), kind: 'reversal', amount_micros, created_at: now() });
	if (status !== 'cancelled')
		tell(
			[user_id],
			'revenue',
			`Your withdrawal was ${status === 'paid' ? 'sent' : 'not sent and is back in your balance'}`,
			'/revenue/transactions'
		);
}
on('POST', '/v1/me/payouts', (call) => {
	const { id: user_id, mfa } = call.user();
	const { id, method, amount_micros, destination, country = '' } = call.body;
	const way = db.methods.find((m) => m.id === method && m.enabled);
	if (!way) throw new Refusal(409, 'method_unavailable', 'this way to withdraw is not available');
	check(mfa, 'two_factor_needed', 'turn on two-factor authentication before you withdraw', 403);
	const again = db.payouts.find((p) => p.id === id);
	if (again) return again;
	check(
		amount_micros >= way.minimum_micros,
		'below_minimum',
		'the amount is below the minimum of this method'
	);
	check(destination.length > 2, 'invalid_destination', 'say where to send it');
	const mine = db.ledger.filter((l) => l.user_id === user_id);
	const available = mine
		.filter((l) => !l.period || availableOn(l.period) <= now().slice(0, 10))
		.reduce((sum, l) => sum + l.amount_micros, 0);
	check(amount_micros <= available, 'not_enough', 'this is more than your available balance', 409);
	const fee_micros = fee(way, amount_micros);
	const about = { method, status: 'requested', note: '', created_at: now(), fee_micros } as const;
	const destination_hint = `${destination.slice(0, 1)}…${destination.slice(-4)}`;
	const made = { ...about, id, amount_micros, destination_hint, country, decided_at: null };
	db.payouts.push({ ...made, user_id, destination });
	db.ledger.unshift({
		...{ ...about, destination_hint, id: newId(), user_id, transaction_id: newId(), payout_id: id },
		...{ kind: 'payout', period: '', amount_micros: -amount_micros, currency: 'USD' }
	});
	return made;
});
on('DELETE', '/v1/me/payouts/{id}', (call) => decided(call.ids[0]!, 'cancelled', '', call.user().id));
on('GET', '/v1/admin/revenue/payouts', (call) => {
	staff(call, 'admin');
	const past = call.query.get('status') === 'decided';
	return { items: db.payouts.filter((p) => (p.status === 'requested') !== past), next_cursor: null };
});
on('POST', '/v1/admin/revenue/payouts/{id}/decision', (call) => {
	staff(call, 'admin');
	check(call.body.note, 'invalid_note', 'write the reference of the payment, or why it is not sent');
	decided(call.ids[0]!, call.body.decision, call.body.note);
});
on('GET', '/v1/admin/revenue/methods', (call) => {
	staff(call, 'admin');
	return { items: db.methods, next_cursor: null };
});
on('PUT', '/v1/admin/revenue/methods/{id}', (call) => {
	staff(call, 'admin');
	const way = db.methods.find((m) => m.id === call.ids[0]);
	if (!way) throw missing();
	const { min_fee_micros, minimum_micros, fee_bps } = call.body;
	const fits = fee_bps <= 5000 && minimum_micros > min_fee_micros;
	check(fits, 'invalid_method', 'the fee is at most 50 percent, and the minimum is above the lowest fee');
	Object.assign(way, call.body);
});
on('GET', '/v1/admin/revenue/rates', (call) => {
	staff(call, 'admin');
	return { items: db.rates.toSorted((a, b) => b.period.localeCompare(a.period)), next_cursor: null };
});
on('POST', '/v1/admin/revenue/rates', (call) => {
	staff(call, 'admin');
	const { period, creator_bps } = call.body;
	check(period > now().slice(0, 7), 'not_future', 'choose a coming month', 409);
	check(creator_bps <= 10_000, 'invalid_rate', 'the share must be 0 to 100');
	db.rates = [...db.rates.filter((r) => r.period !== period), { period, creator_bps }];
});
on('GET', '/v1/admin/revenue/settlements', (call) => {
	staff(call, 'admin');
	return { items: db.settlements, next_cursor: null };
});
on('POST', '/v1/admin/revenue/settlements', (call) => {
	staff(call, 'admin');
	const { period, net_micros } = call.body;
	check(/^\d{4}-\d\d$/.test(period), 'invalid_period', 'choose a month');
	check(period < now().slice(0, 7), 'period_open', 'that month is not over', 409);
	const open = db.settlements.some((s) => s.period === period && !s.reversal_id);
	check(!open, 'already_settled', 'that month is settled', 409);
	const rate = db.rates.filter((r) => r.period <= period).sort((a, b) => b.period.localeCompare(a.period))[0];
	const made: Schemas['settlement'] = {
		...{ period, net_micros, creator_bps: rate?.creator_bps ?? 8000, transaction_id: newId() },
		...{ reversal_id: null, created_at: now() }
	};
	db.settlements.unshift(made);
	return made;
});
on('POST', '/v1/admin/revenue/transactions/{id}/reversal', (call) => {
	staff(call, 'admin');
	const undone = db.settlements.find((s) => s.transaction_id === call.ids[0]);
	if (!undone) throw missing();
	undone.reversal_id ??= newId();
	return { transaction_id: undone.reversal_id };
});

// Everything that is not JSON: signing in, files and pictures.

const accounts = [
	['kitsune', 'Creator', 'has projects, versions, invitations, statistics, revenue and withdrawals'],
	['player', 'New player', 'has nothing yet: shows the empty pages'],
	['momiji', 'Moderator', 'also reviews new projects, flagged versions, reports and appeals'],
	['tanuki', 'Administrator', 'also sets and settles revenue, and sends withdrawals'],
	['kitsune.mfa', 'Creator, with a two-factor code to enter', 'any six digits; 000000 shows the error']
];
const cookie = (value: string) =>
	`__Host-session=${value}; Path=/; Secure; HttpOnly; SameSite=Lax; Max-Age=${value ? 2_592_000 : 0}`;
const html = (body: string) =>
	new Response(
		`<!doctype html><html lang="en"><meta name="viewport" content="width=device-width"><title>Sample accounts</title>
<style>:root{color-scheme:light dark}body{max-width:34rem;margin:4rem auto;padding:0 1rem;font:1rem/1.6 system-ui}li{margin:.75rem 0}</style>${body}`,
		{ headers: { 'content-type': 'text/html; charset=utf-8' } }
	);

/** The pages that wait for news, and how they get them: after any change, whatever it was. */
const looking = new Set<Duplex>();
function announce() {
	const news = JSON.stringify({ topic: 'project' });
	// One whole frame of text, as short as this one needs.
	for (const each of looking)
		each.write(Buffer.concat([Buffer.from([0x81, news.length]), Buffer.from(news)]));
}

/** A picture that is always the same for the same hash. */
function drawing(sha512: string, wide: boolean) {
	const at = (n: number) => parseInt(sha512.slice(n * 2, n * 2 + 2), 16);
	const hue = Math.round((at(0) * 360) / 256);
	const [width, height] = wide ? [64, 36] : [8, 8];
	const cells = wide
		? Array.from({ length: 16 }, (_, x) => {
				const top = 12 + (at(x + 1) % 14);
				return `<path fill="hsl(${hue} 35% ${22 + (at(x) % 12)}%)" d="M${x * 4} ${top}h4v${36 - top}h-4z"/>`;
			})
		: Array.from({ length: 32 }, (_, n) => {
				const [x, y] = [n % 4, Math.floor(n / 4)];
				const fill = `hsl(${hue + (at(n) % 3) * 25} 45% ${30 + (at(n + 1) % 4) * 14}%)`;
				return `<path fill="${fill}" d="M${x} ${y}h1v1h-1zM${7 - x} ${y}h1v1h-1z"/>`;
			});
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width * 25}" height="${height * 25}" shape-rendering="crispEdges"><path fill="hsl(${hue} 45% 70%)" d="M0 0h${width}v${height}H0z"/>${cells.join('')}</svg>`;
}

async function other(
	request: Request,
	url: URL,
	viewer?: Data['users'][number]
): Promise<Response | undefined> {
	const { pathname, searchParams } = url;
	const cors = { 'access-control-allow-origin': '*', 'access-control-allow-headers': 'content-type' };
	if (/^\/v1\/auth\/(github|discord|google|gitlab|microsoft|modrinth|steam)\/start$/.test(pathname)) {
		const to = encodeURIComponent(searchParams.get('redirect') ?? '/');
		const links = accounts.map(
			([name, who, what]) =>
				`<li><a href="/v1/auth/sample?as=${name}&amp;redirect=${to}">${who}</a>: ${what}</li>`
		);
		return html(`<h1>Sign in to the sample data as</h1><ul>${links.join('')}</ul>`);
	}
	if (pathname === '/v1/auth/sample') {
		const to = searchParams.get('redirect') ?? '';
		return new Response(null, {
			status: 303,
			headers: {
				location: /^\/(?![/\\])/.test(to) ? to : '/',
				'set-cookie': cookie((searchParams.get('as') ?? '').replace(/[^a-z.]/g, ''))
			}
		});
	}
	if (pathname === '/v1/auth/pending' && request.method === 'POST')
		return new Response(null, { status: 303, headers: { location: '/', 'set-cookie': cookie('player') } });
	const upload = /^\/uploads\/([^/]+)$/.exec(pathname);
	if (upload) {
		if (request.method === 'OPTIONS')
			return new Response(null, { status: 204, headers: { ...cors, 'access-control-allow-methods': 'PUT' } });
		const to = db.uploads.get(upload[1]!);
		if (to) to.data = new Uint8Array(await request.arrayBuffer());
		return new Response(null, { status: to ? 200 : 404, headers: cors });
	}
	const picture = /^\/[^/]+\/([^/]+)\/plain\/own:([0-9a-f]{128})@/.exec(pathname);
	if (picture) {
		const blob = db.blobs.get(picture[2]!);
		return blob
			? new Response(blob as Uint8Array<ArrayBuffer>)
			: new Response(drawing(picture[2]!, !/:(\d+):\1\b/.test(picture[1]!)), {
					headers: { 'content-type': 'image/svg+xml' }
				});
	}
	// imgproxy fetches what descriptions show from elsewhere; here the address is only passed on.
	const elsewhere = /^\/[^/]+\/rs:fit:1600:0\/([\w-]+)$/.exec(pathname);
	if (elsewhere) {
		const { status, body, headers } = await fetch(Buffer.from(elsewhere[1]!, 'base64url').toString());
		return new Response(body, {
			status,
			headers: { 'content-type': headers.get('content-type') ?? 'image/png' }
		});
	}
	// One cut to a size, as for the projects at Modrinth, is drawn like those of the samples.
	const cut = /^\/[^/]+\/(rs:fill:[\d:]+)\/([\w-]+)\.(?:avif|webp)$/.exec(pathname);
	if (cut)
		return new Response(drawing(hash(cut[2]!), !/:(\d+):\1$/.test(cut[1]!)), {
			headers: { 'content-type': 'image/svg+xml' }
		});
	const download = /^\/v1\/versions\/([^/]+)\/(test-)?download$/.exec(pathname);
	if (download) {
		const { files, status } = version(download[1]);
		const testing = download[2] && isStaff(viewer);
		const wanted = searchParams.get('sha512');
		const file = files.find((f) => (wanted ? f.sha512 === wanted : f.is_primary));
		if (!file || (download[2] ? !testing : status !== 'published')) throw missing();
		const name = encodeURIComponent(file.filename);
		return new Response(
			(db.blobs.get(file.sha512) as Uint8Array<ArrayBuffer> | undefined) ?? 'Sample file of bun run dev.\n',
			{ headers: { 'content-disposition': `attachment; filename*=UTF-8''${name}` } }
		);
	}
	if (/^\/v1\/news\/[^/]+\/banner$/.test(pathname)) {
		const blob = db.blobs.get(new URL(request.url).searchParams.get('v') ?? '');
		return new Response(blob as Uint8Array<ArrayBuffer>, { status: blob ? 200 : 404 });
	}
	const face = /^\/v1\/users\/([^/]+)\/avatar$/.exec(pathname);
	if (face) {
		const { avatar } = person(face[1]!);
		if (!avatar) throw missing();
		const blob = db.blobs.get(avatar);
		if (blob) return new Response(blob as Uint8Array<ArrayBuffer>);
		return new Response(drawing(avatar, false), { headers: { 'content-type': 'image/svg+xml' } });
	}
	const worn = /^\/v1\/users\/[^/]+\/skins\/([^/]+)$/.exec(pathname);
	if (worn) {
		const blob = db.blobs.get(worn[1]!);
		if (!blob) throw missing();
		return new Response(blob as Uint8Array<ArrayBuffer>, { headers: { 'content-type': 'image/png' } });
	}
	if (pathname === '/v1/me/export')
		return Response.json(viewer ?? null, {
			headers: { 'content-disposition': 'attachment; filename="export.json"' }
		});
	if (pathname === '/v1/views') return new Response(null, { status: 204 });
}

// "{slug}" and "{id}" match anything, so the paths with the fewest of them go first.
const holes = (path: string) => path.split('{').length;
let table: [string, RegExp, (call: Call) => unknown][] | undefined;

// The server platform: a machine with three servers, and what its administrators see of it.
type Items<P extends keyof paths> = Answer<P, 'GET'> extends { items: (infer T)[] } ? T : never;
type Host = Schemas['gameServer'];
type Entry = { text: string | null; modified: string };
type Fleet = {
	servers: Host[];
	nodes: Schemas['fleetNode'][];
	/** By the id of the server or node. */
	members: Map<string, Items<'/v1/servers/{id}/members'>[]>;
	invitations: Schemas['serverInvitation'][];
	/** By the id of the server: who asks to join it. */
	requests: Map<string, (Items<'/v1/servers/{id}/requests'> & { declined?: boolean })[]>;
	/** By the id of the server, then by path; a folder has no text. */
	files: Map<string, Map<string, Entry>>;
	content: Map<string, Schemas['serverContent'][]>;
	/** What the console said, and who is listening to it. */
	lines: Map<string, string[]>;
	listeners: Map<string, Set<(line: string) => void>>;
	open: boolean;
	plans: Schemas['fleetPlan'][];
	relays: Items<'/v1/admin/fleet/relays'>[];
	holders: Schemas['fleetHolder'][];
	payments: Schemas['fleetPayment'][];
	/** Of the person who looks: everybody has the same plan here. */
	invoices: Schemas['fleetInvoice'][];
	renews: boolean;
	/** What owners say of their servers, by the id. */
	pages: Map<string, Partial<Schemas['ServerPage']>>;
	/** By the id of the server. */
	snapshots: Map<string, Schemas['serverSnapshots']>;
};
const fleets = new WeakMap<Data, Fleet>();
const allowed = [
	...['join', 'console.read', 'console.command', 'power', 'file.read', 'file.write'],
	...['startup', 'members', 'server.delete'],
	...['backup.create', 'backup.restore', 'backup.delete', 'backup.download']
];
const days = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString();
const none = { memory_mb: 0, cpu_percent: 0, disk_mb: 0 };
const newNode = (name: string): Schemas['fleetNode'] => ({
	...{
		id: newId(),
		name,
		location: '',
		country: 'ID',
		description: '',
		maintenance: false,
		online: true,
		servers: 0
	},
	...{ last_seen_at: now(), created_at: now(), allocated: { ...none, free: none }, auto_update: false },
	update: { version: '4.0.0', command: '', button: true },
	info: {
		...{ version: '3.9.0', os: 'debian 13', arch: 'amd64', cpus: 4, memory_mb: 16384 },
		runtimes: ['native', 'podman', 'docker']
	},
	usage: {
		...{ cpu_percent: 12, memory_used_mb: 4300, disk_free_mb: 41000, disk_total_mb: 80000 },
		...{ received_total: 48_300_000_000, sent_total: 212_000_000_000 },
		...{ read_bytes: 380_000, written_bytes: 1_240_000 }
	}
});
const newServer = (owner: string, node: string, more: Partial<Host>): Host => ({
	...{ id: newId(), owner_id: owner, node_id: node, name: '', permissions: allowed },
	...{ loader: 'paper', game_version: '1.21.4', build: '232', runtime: 'native', memory_mb: 2048 },
	...{ cpu_percent: 0, disk_mb: 0, port: 25565, properties: {}, auto_restart: true, relay: false },
	...{ status: 'stopped', error: '', memory_used_mb: 0, disk_used_mb: 1460, snapshots: null },
	...{ code: hash(newId()).slice(0, 12), public: false, online_mode: true, players: 0, players_most: 20 },
	country: 'ID',
	created_at: now(),
	...more
});
const propertiesOf = (s: Host) =>
	Object.entries({
		...{ 'accepts-transfers': false, 'allow-flight': false, difficulty: 'easy', 'enable-status': true },
		...{ 'enforce-whitelist': false, 'force-gamemode': false, gamemode: 'survival', hardcore: false },
		...{ 'generate-structures': true, 'level-name': 'world', 'level-seed': '' },
		...{ 'level-type': 'minecraft\\:normal', 'log-ips': true, 'max-players': 20, motd: 'A Minecraft Server' },
		...{ 'online-mode': true, 'pause-when-empty-seconds': 60, 'player-idle-timeout': 0, pvp: true },
		...{ 'region-file-compression': 'deflate', 'resource-pack': '', 'server-port': s.port },
		...{ 'simulation-distance': 10, 'spawn-protection': 16, 'view-distance': 10, 'white-list': false },
		...s.properties
	})
		.map(([key, value]) => `${key}=${value}\n`)
		.join('');
const newFiles = (s: Host) =>
	new Map<string, Entry>(
		Object.entries({
			'server.properties': propertiesOf(s),
			'eula.txt': 'eula=true\n',
			'server.jar': 'PK sample',
			logs: null,
			'logs/latest.log': '[Server thread/INFO]: Done (2.1s)!\n',
			world: null,
			'world/level.dat': 'sample'
		}).map(([path, text]) => [path, { text, modified: now() }])
	);
function fleet(): Fleet {
	let f = fleets.get(db);
	if (f) return f;
	const [kitsune, player, , , maple, rowan] = db.users as [Person, Person, Person, Person, Person, Person];
	const node = newNode('Home box');
	node.update = { version: '4.0.0', command: '', button: true };
	const servers = [
		newServer(kitsune.id, node.id, {
			...{ name: 'Kebun', properties: { motd: 'Hello' }, relay: true },
			...{ status: 'running', memory_used_mb: 1210, loader: 'fabric', build: '0.16.10' },
			...{ code: 'a1b2c3d4e5f6', public: true, online_mode: false, players: 26, players_most: 50 }
		}),
		newServer(kitsune.id, node.id, {
			...{ name: 'Copper Valley', loader: 'fabric', memory_mb: 4096, port: 25566, build: '0.16.10' }
		}),
		newServer(kitsune.id, node.id, {
			...{ name: 'Old World', loader: 'vanilla', port: 25567, status: 'crashed' },
			error: 'The server stopped by itself three times in a row. Its console says why.'
		})
	];
	const relayIds = Array.from({ length: 4 }, newId);
	const limits = { nodes: 1, servers: 2, relay_players: 10 };
	const plan = (name: string, description: string, more: Partial<Schemas['fleetPlan']>) => ({
		...{ id: newId(), name, description, limits, is_default: false, active: true },
		...{ price_cents: 0, period_months: 1, year_price_cents: 0 },
		...{ discount_percent: 0, discount_until: null, ...more }
	});
	const plans = [
		plan('Free', 'One machine and a small group of friends', { is_default: true }),
		plan('Village', 'For a community that is there every day', {
			limits: { nodes: 3, servers: 10, relay_players: 40 },
			price_cents: 500,
			year_price_cents: 5000,
			discount_percent: 20
		}),
		plan('City', 'For networks with several machines', {
			limits: { nodes: 10, servers: 50, relay_players: 200 },
			price_cents: 1500,
			year_price_cents: 15000
		})
	].map(priced);
	f = {
		...{ servers, nodes: [node], open: true, plans },
		members: new Map([
			[
				servers[0]!.id,
				[
					{ user_id: maple.id, role: 'operator', granted: [], revoked: [], accepted_at: days(-9) },
					{ user_id: rowan.id, role: 'player', granted: [], revoked: [], accepted_at: null }
				] as unknown as Items<'/v1/servers/{id}/members'>[]
			]
		]),
		requests: new Map([[servers[0]!.id, [{ user_id: rowan.id, created_at: days(-1) }]]]),
		invitations: [
			{
				...{ scope: 'server', id: newId(), name: 'Maple Harbour', role: 'player' },
				...{ invited_by: maple.id, created_at: now() }
			}
		],
		files: new Map(servers.map((s) => [s.id, newFiles(s)])),
		content: new Map(),
		lines: new Map(
			servers.map((s) => [
				s.id,
				[
					`[Server thread/INFO]: Starting minecraft server version ${s.game_version}`,
					'[Server thread/INFO]: Preparing level "world"',
					'[Server thread/WARN]: The view distance of this sample is high for its memory',
					...(s.status === 'crashed'
						? [
								'[Server thread/ERROR]: Encountered an unexpected exception',
								'java.lang.IllegalStateException: a sample of what went wrong',
								'\tat net.minecraft.server.MinecraftServer.runServer(MinecraftServer.java:1)'
							]
						: ['[Server thread/INFO]: Done (2.1s)! For help, type "help"'])
				]
			])
		),
		listeners: new Map(),
		relays: [
			['Jakarta', 'ID', 3],
			['Singapore', 'SG', 1],
			['Frankfurt', 'DE', 2],
			['Virginia', 'US', 0],
			['New York', 'US', 3]
		].map(([name, country, players], i, all) => ({
			...{ id: relayIds[i]!, name: String(name), country: String(country), country_fixed: i === 4 },
			...{ address: `${String(country).toLowerCase()}.relay.example.net:25560`, version: '1' },
			...{
				draining: false,
				enrolled: true,
				token: null,
				token_until: null,
				online: i < 4,
				nodes: i < 4 ? 1 : 0,
				players: Number(players)
			},
			figures:
				i < 4
					? { cpu_percent: 7 + i * 4, memory_mb: 310 + i * 60, memory_total_mb: 960, latency_ms: 14 + i * 71 }
					: null,
			peers:
				i < 4
					? all
							.slice(0, 4)
							.flatMap((_, n) => (n === i ? [] : [{ id: relayIds[n]!, latency_ms: 12 + (n + i) * 58 }]))
					: [],
			...{ last_seen_at: i < 4 ? now() : days(-2), created_at: days(-40 + i * 9) }
		})),
		holders: [maple, rowan].map((u, i) => ({
			...{ user_id: u.id, plan_id: plans[1]!.id, plan: 'Village' },
			...{ given_at: days(-24 + i * 12), expires_at: days(6 + i * 12) }
		})),
		payments: Array.from({ length: 9 }, (_, i) => ({
			...{ id: newId(), user_id: [maple, rowan, player][i % 3]!.id, plan: 'Village' },
			...{ cents: 500, paid_at: days(-5 - i * i * 4) },
			...{ online: i % 3 !== 1, refunded_at: i === 6 ? days(-60) : null }
		})),
		renews: true,
		invoices: [
			{ status: 'open' as const, due: 5, made: -2 },
			{ status: 'paid' as const, due: -25, made: -32 }
		].map(({ status, due, made }) => ({
			...{ id: newId(), plan_id: plans[1]!.id, plan: 'Village', cents: 500, period_months: 1, status },
			...{ due_at: days(due), created_at: days(made), paid_at: status === 'paid' ? days(due) : null }
		})),
		pages: new Map([
			[
				servers[0]!.id,
				{
					title: 'Kebun, the slow farm',
					description:
						'A small world where everybody has a garden. Bring seeds, not swords.\n\nNew people start at the harbour and get a plot from whoever is there.',
					...{ discord: 'https://discord.gg/sample', website: 'https://kebun.example.net/' },
					links: ['https://www.youtube.com/@sample'],
					player_names:
						'kitsune maple Notch tanuki rowan Momiji Ren_2 sora hazel Kuma yuzu Birch Ivy ume Koi Plum Saffron Wren Aki Moss Clover Fern Nori'.split(
							' '
						),
					...{ since: days(-2.3), country: 'ID', location: 'Jakarta' }
				}
			]
		]),
		snapshots: new Map()
	};
	// One that is there from the beginning, and one put there by hand.
	const first = offered('plugin')[0];
	f.content.set(servers[0]!.id, [
		...(first ? [{ ...contentOf(first), version: '0.9.0' }] : []),
		{ file: 'HandMade.jar', enabled: true, size: 48_213, client_only: false },
		{ file: 'smooth-frames-2.1.jar', enabled: true, size: 1_240_000, client_only: true }
	]);
	fleets.set(db, f);
	return f;
}
type Person = Data['users'][number];
const all = <T>(items: T[]) => ({ items, next_cursor: null });
type Asker = { ids: string[]; user: () => Person };
/** What there is, for whoever is signed in: these samples have one machine for everybody. */
const one = <T extends { id: string }>(from: (f: Fleet) => T[], call: Asker) => {
	call.user();
	const found = from(fleet()).find((x) => x.id === call.ids[0]);
	if (!found) throw missing();
	return found;
};
const server = (call: Asker) => one((f) => f.servers, call);
const node = (call: Asker) => one((f) => f.nodes, call);
const without = <T>(list: T[], gone: (item: T) => boolean) => {
	const at = list.findIndex(gone);
	if (at < 0) throw missing();
	list.splice(at, 1);
};
const later = (seconds: number, then: () => void) => void setTimeout(then, seconds * 1000).unref();
function say(id: string, line: string) {
	const { lines, listeners } = fleet();
	lines.set(id, [...(lines.get(id) ?? []), line]);
	for (const listener of listeners.get(id) ?? []) listener(line);
}
/** Through what is in between to the end, as a real machine takes a moment. */
function pass(s: Host, through: string, end: string, line: string) {
	Object.assign(s, { status: through, error: '' });
	later(3, () => {
		if (s.status !== through) return;
		Object.assign(s, { status: end, memory_used_mb: end === 'running' ? Math.round(s.memory_mb * 0.4) : 0 });
		say(s.id, `[Server thread/INFO]: ${line}`);
	});
}

on('GET', '/v1/me/plan', (call) => {
	const { username } = call.user();
	const { plans, nodes, servers } = fleet();
	const { renews, invoices } = fleet();
	// One of the people has the plan that everybody begins with.
	if (username === 'player')
		return { ...plans[0]!, usage: { nodes: 1, servers: 1 }, expires_at: null, renews: false, payments: true };
	const until = invoices.find((i) => i.status === 'open')?.due_at ?? days(35);
	return {
		...{ ...plans[1]!, usage: { nodes: nodes.length, servers: servers.length } },
		...{ expires_at: until, renews, payments: true }
	};
});
on('GET', '/v1/plans', () => all(fleet().plans.filter((p) => p.is_default || p.active)));
/** With the prices of today, as the service works them out. */
function priced(p: Omit<Schemas['fleetPlan'], 'sale_cents' | 'sale_year_cents'>): Schemas['fleetPlan'] {
	const over = p.discount_until && Date.parse(p.discount_until) < Date.now();
	const kept = over ? 100 : 100 - p.discount_percent;
	const off = (cents: number) => Math.floor((cents * kept + 50) / 100);
	return { ...p, sale_cents: off(p.price_cents), sale_year_cents: off(p.year_price_cents) };
}
on('GET', '/v1/me/invoices', (call) => (call.user(), all(fleet().invoices)));
on('POST', '/v1/me/subscription', (call) => {
	call.user();
	const f = fleet();
	const plan = f.plans.find((p) => p.id === call.body.plan_id && p.price_cents);
	check(plan, 'invalid_plan', 'no such plan to buy');
	for (const i of f.invoices) if (i.status === 'open') i.status = 'void';
	const yearly = !!call.body.yearly;
	const made = {
		...{ id: newId(), plan_id: plan.id, plan: plan.name },
		cents: yearly ? plan.sale_year_cents : plan.sale_cents,
		...{ period_months: yearly ? 12 : plan.period_months, status: 'open' as const },
		...{ due_at: days(3), created_at: now(), paid_at: null }
	};
	f.invoices.unshift(made);
	return made;
});
on('DELETE', '/v1/me/subscription', (call) => {
	call.user();
	const f = fleet();
	f.renews = false;
	for (const i of f.invoices) if (i.status === 'open') i.status = 'void';
});
const bill = (call: Asker) => one((f) => f.invoices, call);
on('POST', '/v1/me/invoices/{id}/pay', (call) => {
	const { id, status } = bill(call);
	check(status === 'open', 'not_open', 'this invoice is not open any more', 409);
	// In place of PayPal, which sends people back to the same address.
	return { url: `/settings/plan?invoice=${id}` };
});
on('POST', '/v1/me/invoices/{id}/capture', (call) => {
	const found = bill(call);
	if (found.status === 'open') Object.assign(found, { status: 'paid', paid_at: now() });
	fleet().renews = true;
	return found;
});
/** What the filters of a list leave: the name, the state, the node and the owner. */
const narrowed = <T extends { name: string; status?: string; node_id?: string; owner_id?: string }>(
	list: T[],
	query: URLSearchParams
) =>
	list.filter(
		(x) =>
			x.name.toLowerCase().includes((query.get('q') ?? '').toLowerCase()) &&
			(!query.get('status') ||
				query
					.get('status')!
					.split(',')
					.includes(x.status ?? '')) &&
			(!query.get('node_id') || x.node_id === query.get('node_id')) &&
			(!query.get('owner_id') || x.owner_id === query.get('owner_id'))
	);
on('GET', '/v1/servers', (call) => (call.user(), all(narrowed(fleet().servers, call.query))));

const shots = (call: Asker) => {
	const s = server(call);
	const { snapshots } = fleet();
	if (!snapshots.has(s.id))
		snapshots.set(s.id, {
			items: [2, 26, 74].map((hours, i) => ({
				...{ name: `20260101-0${i}0000-${i ? 'auto' : 'hand'}`, at: days(-hours / 24) },
				...{ size: 412_000_000 - i * 9_000_000, auto: i > 0, worlds_only: i === 2 },
				software: `${s.loader} ${s.game_version}`
			})),
			...{ doing: '', failed: '', free: 41_000 * 2 ** 20 },
			folder: `/var/lib/modkitsu/snapshots/${s.id}`
		});
	return snapshots.get(s.id)!;
};
on('GET', '/v1/servers/{id}/snapshots', shots);
on('POST', '/v1/servers/{id}/snapshots', (call) => {
	const list = shots(call);
	const { loader, game_version } = server(call);
	check(!list.doing, 'snapshot_error', 'another snapshot is being made');
	list.doing = 'make';
	later(4, () => {
		list.doing = '';
		list.items.unshift({
			...{ name: `${now().replace(/\D/g, '').slice(0, 8)}-${now().replace(/\D/g, '').slice(8, 14)}-hand` },
			...{ at: now(), size: 414_000_000, auto: false, worlds_only: !!call.body.worlds_only },
			software: `${loader} ${game_version}`
		});
	});
});
on('POST', '/v1/servers/{id}/snapshots/{name}/restore', (call) => {
	const list = shots(call);
	check(server(call).status !== 'running', 'snapshot_error', 'stop the server first');
	list.doing = 'restore';
	later(4, () => void (list.doing = ''));
});
on('DELETE', '/v1/servers/{id}/snapshots/{name}', (call) =>
	without(shots(call).items, (x) => x.name === call.ids[1])
);
on('POST', '/v1/servers', (call) => {
	const { name, node_id, loader, game_version, memory_mb, port, relay, eula } = call.body;
	const { cpu_percent = 0, disk_mb = 0 } = call.body;
	const f = fleet();
	check(eula, 'eula_required', 'accept the Minecraft EULA first');
	check(name?.trim(), 'invalid_name', 'give it a name');
	const taken = f.servers.some((s) => s.node_id === node_id && s.port === port);
	check(!taken, 'port_taken', 'another server of this node has this port', 409);
	const made = newServer(call.user().id, node_id, {
		...{ name, loader, game_version, memory_mb, cpu_percent, disk_mb, port, relay: !!relay },
		runtime: call.body.runtime ?? 'native'
	});
	f.servers.unshift(made);
	f.files.set(made.id, newFiles(made));
	pass(made, 'installing', 'stopped', 'Installed');
	return made;
});
on('GET', '/v1/servers/{id}', server);
on('PATCH', '/v1/servers/{id}', (call) => {
	const { properties, snapshots, ...rest } = call.body;
	const s = server(call);
	if (snapshots) s.snapshots = snapshots.every_hours ? snapshots : null;
	Object.assign(s, rest, properties && { properties: { ...s.properties, ...properties } });
	if (properties) filesOf(s.id).set('server.properties', { text: propertiesOf(s), modified: now() });
	return s;
});
on('DELETE', '/v1/servers/{id}', (call) => {
	const { id } = server(call);
	without(fleet().servers, (s) => s.id === id);
});
on('POST', '/v1/servers/{id}/power', (call) => {
	const s = server(call);
	const { action } = call.body;
	const up = ['starting', 'running', 'stopping'].includes(s.status);
	check(action === 'start' ? !up && s.status !== 'installing' : up, 'wrong_state', 'not possible now', 409);
	if (action === 'kill') Object.assign(s, { status: 'stopped', memory_used_mb: 0 });
	else if (action === 'stop') pass(s, 'stopping', 'stopped', 'Stopping server');
	else pass(s, 'starting', 'running', 'Done (2.1s)! For help, type "help"');
});
on('POST', '/v1/servers/{id}/reinstall', (call) => {
	const s = server(call);
	const version = call.body?.game_version ?? s.game_version;
	check(s.status !== 'running' || version === s.game_version, 'running', 'stop the server first', 409);
	s.game_version = version;
	pass(s, 'installing', 'stopped', 'Installed');
});
on('POST', '/v1/servers/{id}/console', (call) => {
	const s = server(call);
	check(s.status === 'running', 'not_running', 'the server does not run', 409);
	say(s.id, `[Server thread/INFO]: You typed: ${call.body.line}`);
});
const hour = (call: Call<never>) => {
	call.user();
	return all(
		Array.from({ length: 360 }, (_, i) => ({
			at: new Date(Date.now() - (359 - i) * 10_000).toISOString(),
			cpu_percent: 40 + 30 * Math.sin(i / 20) + (i % 7),
			memory_mb: 900 + i,
			received_bytes: 20_000 + 9_000 * Math.sin(i / 9),
			sent_bytes: 90_000 + 40_000 * Math.sin(i / 15),
			received_total: 7_200_000 + 20_000 * i,
			sent_total: 31_000_000 + 90_000 * i,
			disk_mb: 1380 + i / 5,
			read_bytes: 400_000 + 390_000 * Math.sin(i / 11),
			written_bytes: 900_000 + 700_000 * Math.sin(i / 23)
		}))
	);
};
on('GET', '/v1/servers/{id}/metrics', hour);
on('GET', '/v1/nodes/{id}/metrics', hour);

const crew = (call: Asker) => {
	call.user();
	const { members } = fleet();
	const id = call.ids[0]!;
	if (!members.has(id)) members.set(id, []);
	return members.get(id)!;
};
for (const kind of ['servers', 'nodes'] as const) {
	on('GET', `/v1/${kind}/{id}/members`, (call) => all(crew(call)));
	on('POST', `/v1/${kind}/{id}/members`, (call) => {
		const { user_id, role } = call.body;
		const list = crew(call);
		check(!list.some((m) => m.user_id === user_id), 'already_member', 'they are already here', 409);
		list.push({
			user_id,
			role,
			granted: [],
			revoked: [],
			accepted_at: null
		} as unknown as (typeof list)[number]);
	});
	on('PATCH', `/v1/${kind}/{id}/members/{user_id}`, (call) => {
		const found = crew(call).find((m) => m.user_id === call.ids[1]);
		if (!found) throw missing();
		Object.assign(found, call.body);
	});
	on('DELETE', `/v1/${kind}/{id}/members/{user_id}`, (call) =>
		without(crew(call), (m) => m.user_id === call.ids[1])
	);
}
const asking = (id: string) => {
	const { requests } = fleet();
	if (!requests.has(id)) requests.set(id, []);
	return requests.get(id)!;
};
const answered = (call: Asker) => {
	const found = asking(server(call).id).find((r) => r.user_id === call.ids[1] && !r.declined);
	if (!found) throw missing();
	return found;
};
on('GET', '/v1/servers/{id}/requests', (call) => all(asking(server(call).id).filter((r) => !r.declined)));
on('POST', '/v1/servers/{id}/requests/{user_id}', (call) => {
	const { user_id } = answered(call);
	without(asking(call.ids[0]!), (r) => r.user_id === user_id);
	const player = { user_id, role: 'player', granted: [], revoked: [], accepted_at: now() };
	const list = crew(call);
	if (list.some((m) => m.user_id === user_id)) without(list, (m) => m.user_id === user_id);
	list.push(player as unknown as (typeof list)[number]);
});
on('DELETE', '/v1/servers/{id}/requests/{user_id}', (call) => void (answered(call).declined = true));
on('POST', '/v1/play/{code}/request', (call) => {
	const { id } = call.user();
	const s = coded(call.ids[0]);
	const p = pageOf(s, call.viewer);
	check(!p.may_join, 'may_join', 'you may join this server already', 409);
	check(!p.asked, 'already_asked', 'you have asked already', 409);
	asking(s.id).push({ user_id: id, created_at: now() });
});
on('GET', '/v1/me/server-invitations', (call) => (call.user(), { items: fleet().invitations }));
on('POST', '/v1/me/server-invitations/{id}/accept', (call) => {
	const f = fleet();
	const { name, invited_by } = f.invitations.find((i) => i.id === call.ids[0]) ?? {};
	without(f.invitations, (i) => i.id === call.ids[0]);
	const state = { relay: true, status: 'running', permissions: ['join'] } as const;
	f.servers.push(newServer(invited_by!, newId(), { name, ...state, permissions: [...state.permissions] }));
});
on('DELETE', '/v1/me/server-invitations/{id}', (call) =>
	without(fleet().invitations, (i) => i.id === call.ids[0])
);

const filesOf = (id: string) => {
	const found = fleet().files.get(id);
	if (!found) throw missing();
	return found;
};
/** A path and everything below it. */
const under = (files: Map<string, Entry>, path: string) =>
	[...files].filter(([at]) => at === path || at.startsWith(`${path}/`));
on('GET', '/v1/servers/{id}/files', (call) => {
	const files = filesOf(server(call).id);
	const at = call.query.get('path') ?? '';
	if (at && !files.has(at)) throw missing();
	return {
		items: [...files]
			.filter(([path]) => path !== at && path.slice(0, Math.max(0, path.lastIndexOf('/'))) === at)
			.map(([path, { text, modified }]) => ({
				...{ name: path.split('/').at(-1)!, dir: text === null, size: text?.length ?? 0, modified }
			}))
	};
});
on('POST', '/v1/servers/{id}/files', (call) => {
	const files = filesOf(server(call).id);
	const { op, path = '', to = '', paths = [] } = call.body;
	const put = (at: string, text: string | null) => files.set(at, { text, modified: now() });
	if (op === 'rename' || op === 'copy') check(!files.has(to), 'file_error', `${to} exists already`);
	if (op === 'mkdir') put(path, null);
	else if (op === 'zip') put(to, `sample of ${paths}`);
	else if (op === 'unzip') put(path.replace(/\.zip$/i, ''), null);
	else if (op === 'rename') {
		for (const [at, entry] of under(files, path)) {
			files.delete(at);
			files.set(to + at.slice(path.length), entry);
		}
	} else if (op === 'copy') {
		for (const [at, entry] of under(files, path)) files.set(to + at.slice(path.length), { ...entry });
	} else for (const each of path ? [path] : paths) for (const [at] of under(files, each)) files.delete(at);
});

const FITS = { plugin: ['paper', 'spigot', 'bukkit'], mod: ['fabric'] };
/** Some of the samples as if they came from Modrinth, so that both kinds of link can be tried. */
const siteOf = (p: Data['projects'][number]) =>
	db.projects.indexOf(p) % 3 ? ('modkitsu' as const) : ('modrinth' as const);
const iconOf = (p: Data['projects'][number]) =>
	siteOf(p) === 'modkitsu' ? p.icon : `https://cdn.modrinth.com/data/${p.slug}/icon.png`;
const offered = (type: keyof typeof FITS) =>
	db.projects.filter(
		(p) =>
			p.type === type &&
			p.visibility === 'public' &&
			db.versions.some(
				(v) =>
					v.project_id === p.id &&
					v.status === 'published' &&
					v.game_versions.includes('1.21.4') &&
					v.loaders.some((l) => FITS[type].includes(l))
			)
	);
const contentOf = (p: Data['projects'][number]): Schemas['serverContent'] => ({
	...{ file: `${p.slug}-1.0.0.jar`, enabled: true, size: 214_000, source: siteOf(p), project_id: p.id },
	...{ version_id: `${p.id}-1`, title: p.title, icon: iconOf(p), slug: p.slug, version: '1.0.0' },
	client_only: false
});
const installedOn = (call: Asker) => {
	const s = server(call);
	const { content } = fleet();
	if (!content.has(s.id)) content.set(s.id, []);
	return { s, list: content.get(s.id)! };
};
on('GET', '/v1/servers/{id}/content', (call) => ({ items: installedOn(call).list }));
const sharing = new Set<string>();
const clientFiles = (on: boolean) => ({
	...{ on, files: on ? 42 : 0 },
	kept_back: on ? ['config/discord-bridge.toml'] : []
});
on('GET', '/v1/servers/{id}/client-files', (call) => {
	installedOn(call);
	return { ...clientFiles(sharing.has(call.ids[0]!)), files: 0, kept_back: [] };
});
on('PUT', '/v1/servers/{id}/client-files', (call) => {
	installedOn(call);
	sharing[call.body.on ? 'add' : 'delete'](call.ids[0]!);
	return clientFiles(!!call.body.on);
});
on('GET', '/v1/servers/{id}/content/updates', (call) => ({
	items: installedOn(call)
		.list.filter((c) => c.source && c.version !== '1.0.0')
		.map((c) => ({
			...{ file: c.file, source: c.source!, project_id: c.project_id! },
			...{ version_id: `${c.project_id}-1`, version: '1.0.0' }
		}))
}));
on('POST', '/v1/servers/{id}/content', (call) => {
	const { s, list } = installedOn(call);
	check(s.loader !== 'vanilla', 'no_content', 'vanilla takes no plugins or mods', 409);
	const p = db.projects.find((x) => x.id === call.body.project_id);
	if (!p) throw missing();
	const made = contentOf(p);
	const old = list.findIndex((c) => c.project_id === p.id);
	if (old < 0) list.push(made);
	else list[old] = { ...made, enabled: list[old]!.enabled };
	return { items: [made] };
});
on('PATCH', '/v1/servers/{id}/content', (call) => {
	const found = installedOn(call).list.find(
		(c) => c.file === call.body.file && c.client_only === !!call.body.client_only
	);
	if (!found) throw missing();
	found.enabled = call.body.enabled;
});
on('DELETE', '/v1/servers/{id}/content', (call) =>
	without(
		installedOn(call).list,
		(c) =>
			c.file === call.query.get('file') &&
			String(c.client_only) === (call.query.get('client_only') ?? 'false')
	)
);
on('GET', '/v1/content/search', (call) => {
	const type = call.query.get('type') as keyof typeof FITS;
	const [q, source] = [call.query.get('q')?.toLowerCase() ?? '', call.query.get('source')];
	const from = (Number(call.query.get('page') ?? 1) - 1) * 8;
	const found = offered(type in FITS ? type : 'mod').filter(
		(p) => `${p.title} ${p.summary}`.toLowerCase().includes(q) && (!source || siteOf(p) === source)
	);
	return {
		items: found.slice(from, from + 8).map((p) => ({
			...{ id: p.id, slug: p.slug, type: p.type, title: p.title, summary: p.summary, icon: iconOf(p) },
			...{ downloads: p.downloads, updated_at: p.updated_at, authors: ['Maple'], categories: [] },
			...{ followers: 0, loaders: FITS[type], marks: [], sources: [{ source: siteOf(p), id: p.id }] }
		})),
		more: found.length > from + 8,
		next: '',
		away: []
	};
});

const counted = () => {
	const { nodes, servers } = fleet();
	return nodes.map((n) => {
		const on = servers.filter((s) => s.node_id === n.id);
		const sum = (key: keyof typeof none) => on.reduce((all, s) => all + s[key], 0);
		const given = { memory_mb: sum('memory_mb'), cpu_percent: sum('cpu_percent'), disk_mb: sum('disk_mb') };
		const free = {
			memory_mb: n.info!.memory_mb! - given.memory_mb,
			cpu_percent: 100 * n.info!.cpus! - given.cpu_percent,
			disk_mb: n.usage!.disk_free_mb! - given.disk_mb
		};
		return { ...n, servers: on.length, allocated: { ...given, free } };
	});
};
on('GET', '/v1/nodes', (call) => (call.user(), all(narrowed(counted(), call.query))));
on('GET', '/v1/nodes/{id}', (call) => counted().find((n) => n.id === node(call).id)!);
on('POST', '/v1/nodes/enrollments', (call) => {
	call.user();
	// As if the command was run a few seconds later.
	const { nodes } = fleet();
	later(6, () => nodes.push(newNode(`node-${nodes.length + 1}`)));
	const command = `curl -fsSL ${call.origin}/v1/agent.sh | sudo sh -s -- --token sample`;
	return { command, token: 'sample', expires_at: days(0.01) } as Answer<'/v1/nodes/enrollments', 'POST'>;
});
on('PATCH', '/v1/nodes/{id}', (call) => Object.assign(node(call), call.body));
on('POST', '/v1/nodes/{id}/update', (call) => {
	const n = node(call);
	if (n.info) n.info.version = n.update?.version ?? n.info.version;
	n.update = null;
	return undefined as never;
});
on('DELETE', '/v1/nodes/{id}', (call) => {
	const { id } = node(call);
	const f = fleet();
	without(f.nodes, (n) => n.id === id);
	f.servers = f.servers.filter((s) => s.node_id !== id);
});
on('GET', '/v1/loaders', () => ({
	items: [
		['paper', 'Paper', 'plugin', 'Fast and stable. The usual choice for plugins.'],
		['purpur', 'Purpur', 'plugin', 'Paper with many more settings for the game.'],
		['folia', 'Folia', 'plugin', 'Paper for very many players at once. Only plugins made for it work.'],
		['leaves', 'Leaves', 'plugin', 'Paper that keeps vanilla machines and farms working.'],
		['fabric', 'Fabric', 'mod', 'Light, and quick to support new versions.'],
		['quilt', 'Quilt', 'mod', 'A fork of Fabric. Most Fabric mods work.'],
		['neoforge', 'NeoForge', 'mod', 'For big mods and modpacks of recent versions.'],
		['forge', 'Forge', 'mod', 'For big mods and modpacks of older versions.'],
		['vanilla', 'Vanilla', '', 'The server from Mojang, without plugins or mods.']
	].map(([id, name, takes, about]) => ({ id: id!, name: name!, takes: takes!, about: about! }))
}));
on('GET', '/v1/loaders/{id}/versions', () => ({
	items: ['1.21.4', '1.21.1', '1.20.1'].map((id) => ({ id, stable: true }))
}));
on('GET', '/v1/listings', () => all([]));

/** What others see of a server, and whether whoever looks may join. */
const pageOf = (s: Host, viewer?: Person): Schemas['ServerPage'] => {
	const { members, pages } = fleet();
	const running = s.status === 'running';
	const mine = s.owner_id === viewer?.id || !!members.get(s.id)?.some((m) => m.user_id === viewer?.id);
	const own = fleet()
		.requests.get(s.id)
		?.find((r) => r.user_id === viewer?.id);
	const page = {
		...{ title: s.name, description: '', address: '', discord: '', website: '', links: [], hidden: false },
		...{ icon: '', banner: '', player_names: [], since: null, country: '', location: '', ...pages.get(s.id) }
	};
	return {
		...{ id: s.id, code: s.code, public: s.public, owner_id: s.owner_id, online_mode: s.online_mode },
		...{ loader: s.loader, game_version: s.game_version, relay: s.relay, running },
		...{ players: running ? s.players : 0, players_most: running ? s.players_most : 0 },
		...page,
		...(!running && { player_names: [], since: null }),
		may_join: mine || (s.public && !page.hidden),
		client_files: sharing.has(s.id),
		asked: mine || !own ? '' : own.declined ? 'declined' : 'pending'
	};
};
const coded = (code: string | undefined) => {
	const found = fleet().servers.find((s) => s.code === code);
	if (!found) throw missing();
	return found;
};
on('GET', '/v1/play', ({ query, viewer }) =>
	all(
		fleet()
			.servers.map((s) => pageOf(s, viewer))
			.filter(
				(p) =>
					p.public &&
					!p.hidden &&
					p.running &&
					p.title.toLowerCase().includes((query.get('q') ?? '').toLowerCase()) &&
					(!query.get('accounts') || p.online_mode === (query.get('accounts') === 'microsoft'))
			)
	)
);
on('GET', '/v1/play/{code}', ({ ids, viewer }) => pageOf(coded(ids[0]), viewer));
on('GET', '/v1/play/{code}/mods', ({ ids }) => {
	coded(ids[0]);
	const none = {
		source: '' as const,
		project_id: '',
		version_id: '',
		title: '',
		icon: '',
		slug: '',
		version: '',
		client_only: false
	};
	const listed = offered('mod').slice(0, 3);
	return {
		items: [
			...listed.map((c, i) => {
				const { file, title, icon, version, project_id, version_id } = contentOf(c) as unknown as Record<
					string,
					string
				>;
				return {
					...{ ...none, file: file!, size: 210_000 + i, sha512: hash(file!).padEnd(128, '0') },
					...{
						source: 'modkitsu' as const,
						project_id: project_id!,
						version_id: version_id!,
						title: title!,
						icon: icon!
					},
					...{
						version: version!,
						client_side: i === 2 ? 'unsupported' : 'required',
						url: '/v1/versions/sample/download'
					}
				};
			}),
			// As many as a large pack has.
			...Array.from({ length: 60 }, (_, i) => ({
				...{
					...none,
					file: `sample-${i + 1}.jar`,
					size: 90_000 + i,
					sha512: hash(`sample ${i}`).padEnd(128, '0')
				},
				...{
					source: i % 2 ? ('modrinth' as const) : ('curseforge' as const),
					project_id: `s${i}`,
					version_id: `v${i}`
				},
				...{ title: `Sample mod ${i + 1}`, version: `1.${i}.0`, client_only: i % 9 === 4 },
				...{
					client_side: i % 4 === 3 ? 'unsupported' : 'required',
					url: 'https://cdn.modrinth.com/sample.jar'
				}
			})),
			{ ...none, file: 'garden-tweaks.jar', size: 48_213, sha512: '0'.repeat(128), client_side: '', url: '' }
		]
	} as never;
});
on('GET', '/v1/servers/{id}/page', (call) => pageOf(server(call), call.viewer));
on('PUT', '/v1/servers/{id}/page', (call) => {
	const s = server(call);
	const { public: open, ...page } = call.body;
	check(!open || page.title, 'invalid_title', 'a public server needs a title');
	check(!open || page.description, 'invalid_description', 'a public server needs a description');
	check(!open || s.relay || page.address, 'address_required', 'say at which address players join');
	s.public = open;
	fleet().pages.set(s.id, { ...fleet().pages.get(s.id), ...page });
	return pageOf(s, call.viewer);
});
on('POST', '/v1/servers/{id}/page/code', (call) => {
	const s = server(call);
	s.code = hash(newId()).slice(0, 12);
	return pageOf(s, call.viewer);
});
on('PATCH', '/v1/admin/fleet/servers/{id}', (call) => {
	run(call);
	const s = server(call);
	fleet().pages.set(s.id, { ...fleet().pages.get(s.id), ...call.body });
});
on('DELETE', '/v1/servers/{id}/pictures/{kind}', (call) => {
	const s = server(call);
	fleet().pages.set(s.id, { ...fleet().pages.get(s.id), [call.ids[1]!]: '' });
	return pageOf(s, call.viewer);
});

/** For administrators only. */
const run = (call: Call | Call<never>) => (staff(call, 'admin'), fleet());
on('GET', '/v1/admin/fleet/settings', (call) => ({ open: run(call).open }));
on('PUT', '/v1/admin/fleet/settings', (call) => void (run(call).open = call.body.open));
on('GET', '/v1/admin/fleet/overview', (call) => {
	const { nodes, servers, relays, holders, payments } = run(call);
	const today = new Date();
	return {
		...{ nodes: nodes.length, nodes_online: nodes.filter((n) => n.online).length },
		servers: servers.length,
		servers_running: servers.filter((s) => s.status === 'running').length,
		servers_crashed: servers.filter((s) => s.status === 'crashed').length,
		memory_mb: servers.reduce((sum, s) => sum + s.memory_mb, 0),
		owners: new Set(servers.map((s) => s.owner_id)).size,
		...{ relays: relays.length, relays_online: relays.filter((r) => r.online).length },
		players: relays.reduce((sum, r) => sum + r.players, 0),
		holders: holders.length,
		due_soon: holders.filter((h) => h.expires_at && h.expires_at < days(7)).length,
		income: Array.from({ length: 12 }, (_, i) => {
			const first = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - 11 + i, 1));
			const month = first.toISOString().slice(0, 7);
			const paid = payments.filter((p) => p.paid_at.startsWith(month));
			return { month, cents: paid.reduce((sum, p) => sum + p.cents, 0) };
		})
	};
});
on('GET', '/v1/admin/fleet/nodes', (call) => {
	const { nodes, servers } = run(call);
	const online = call.query.get('online');
	return all(
		narrowed(
			nodes.map(({ id, name, info, usage, online, created_at }) => ({
				...{ id, name, info, usage, online, last_seen_at: now(), created_at, owner_id: db.users[0]!.id },
				servers: servers.filter((s) => s.node_id === id).length
			})),
			call.query
		).filter((n) => !online || String(n.online) === online)
	);
});
on('GET', '/v1/admin/fleet/servers', (call) => all(narrowed(run(call).servers, call.query)));
on('GET', '/v1/admin/fleet/holders', (call) => all(run(call).holders));
on('GET', '/v1/admin/fleet/payments', (call) => all(run(call).payments));
on('PUT', '/v1/admin/fleet/users/{id}/plan', (call) => {
	const f = run(call);
	const { plan_id, expires_at = null, paid_cents } = call.body;
	const plan = f.plans.find((p) => p.id === plan_id);
	if (!plan) throw missing();
	const user_id = person(call.ids[0]!).id;
	f.holders = f.holders.filter((h) => h.user_id !== user_id);
	if (!plan.is_default)
		f.holders.unshift({ user_id, plan_id: plan.id, plan: plan.name, given_at: now(), expires_at });
	if (paid_cents)
		f.payments.unshift({
			...{ id: newId(), user_id, plan: plan.name, cents: paid_cents, paid_at: now() },
			...{ online: false, refunded_at: null }
		});
});
on('GET', '/v1/admin/fleet/plans', (call) => all(run(call).plans));
on('POST', '/v1/admin/fleet/plans', (call) => {
	const { plans } = run(call);
	const fresh = { id: newId(), description: '', limits: {}, is_default: false, active: true };
	const prices = { price_cents: 0, period_months: 1, year_price_cents: 0 };
	const none = { discount_percent: 0, discount_until: null };
	const made = priced({ ...fresh, ...prices, ...none, ...call.body } as Schemas['fleetPlan']);
	plans.push(made);
	return made;
});
on('PATCH', '/v1/admin/fleet/plans/{id}', (call) => {
	run(call);
	const plan = one((f) => f.plans, call);
	if ('discount_percent' in call.body) plan.discount_until = null;
	return Object.assign(plan, priced({ ...plan, ...call.body }));
});
on('GET', '/v1/admin/fleet/relays', (call) => all(run(call).relays));
on('GET', '/v1/admin/fleet/relays/{id}', (call) => {
	const node = run(call).nodes[0]!;
	const relay = one((f) => f.relays, call);
	const node_list = relay.online
		? [{ id: node.id, name: node.name, latency_ms: relay.figures!.latency_ms / 2 }]
		: [];
	return { ...relay, node_list };
});
on('GET', '/v1/admin/fleet/relays/{id}/metrics', (call) => {
	const relay = one((f) => f.relays, call);
	const [step, count] = { '1h': [60, 60], '24h': [300, 288], '7d': [1800, 336], '30d': [7200, 360] }[
		call.query.get('range') ?? '1h'
	]!;
	const wave = (i: number, over: number) => 1 + 0.6 * Math.sin(i / over) + (i % 5) / 20;
	const items = Array.from({ length: relay.enrolled ? count! : 0 }, (_, i) => ({
		at: new Date(Date.now() - (count! - 1 - i) * step! * 1000).toISOString(),
		...{
			cpu_percent: 9 * wave(i, 17),
			memory_mb: 320 + 30 * wave(i, 60),
			players: Math.round(3 * wave(i, 23))
		},
		...{ received_bytes: 140_000 * wave(i, 23), sent_bytes: 150_000 * wave(i, 23) },
		latency_ms: i % 90 === 40 ? null : 14 * wave(i, 31)
	}));
	const sum = (key: 'received_bytes' | 'sent_bytes') =>
		Math.round(items.reduce((all, s) => all + s[key] * step!, 0));
	return {
		...{ items, next_cursor: null, step_seconds: step! },
		...{ received_total: sum('received_bytes'), sent_total: sum('sent_bytes') }
	};
});
on('POST', '/v1/admin/fleet/relays', (call) => {
	const made = {
		...{
			id: newId(),
			country: '',
			country_fixed: !!call.body.country,
			figures: null,
			peers: [],
			...call.body,
			version: '',
			draining: false,
			enrolled: false,
			token: 'sample',
			token_until: days(7)
		},
		...{ online: false, nodes: 0, players: 0, last_seen_at: null, created_at: now() }
	} as Items<'/v1/admin/fleet/relays'>;
	run(call).relays.push(made);
	return { ...made, token: 'sample' } as unknown as Answer<'/v1/admin/fleet/relays', 'POST'>;
});
on('POST', '/v1/admin/fleet/relays/{id}/token', (call) => {
	const relay = one((f) => f.relays, call);
	Object.assign(relay, { token: `sample-${newId().slice(0, 8)}`, token_until: days(7) });
	return { id: relay.id, token: relay.token! };
});
on('PATCH', '/v1/admin/fleet/relays/{id}', (call) => {
	run(call);
	return Object.assign(
		one((f) => f.relays, call),
		call.body
	) as never;
});
on('DELETE', '/v1/admin/fleet/relays/{id}', (call) => without(run(call).relays, (r) => r.id === call.ids[0]));

/** What no table of JSON answers fits: the console, which stays open, and files as they are. */
async function hosted(request: Request, url: URL, viewer?: Person): Promise<Response | undefined> {
	const drawn = /^\/v1\/play\/[^/]+\/pictures\/(?:icon|banner)$/.test(url.pathname);
	const blob = drawn && db.blobs.get(url.searchParams.get('v') ?? '');
	if (drawn && !blob) throw missing();
	if (blob) return new Response(blob as Uint8Array<ArrayBuffer>);
	const [, pictured, kind] = /^\/v1\/servers\/([^/]+)\/pictures\/(icon|banner)$/.exec(url.pathname) ?? [];
	if (pictured && request.method === 'PUT') {
		const s = fleet().servers.find((x) => x.id === pictured);
		if (!s) throw missing();
		const data = new Uint8Array(await request.arrayBuffer());
		db.blobs.set(hash(data), data);
		const at = `/v1/play/${s.code}/pictures/${kind}?v=${hash(data)}`;
		fleet().pages.set(s.id, { ...fleet().pages.get(s.id), [kind!]: at });
		return Response.json(pageOf(s, viewer));
	}
	const [, id, what] =
		/^\/v1\/servers\/([^/]+)\/(console|files\/content|snapshots\/[^/]+\/content)$/.exec(url.pathname) ?? [];
	if (!id || (what === 'console' && request.method !== 'GET')) return;
	check(viewer, 'unauthenticated', 'sign in first', 401);
	if (what === 'files/content') {
		const files = filesOf(id);
		const path = url.searchParams.get('path') ?? '';
		if (request.method === 'PUT') {
			files.set(path, { text: await request.text(), modified: now() });
			return new Response(null, { status: 204 });
		}
		const text = files.get(path)?.text;
		if (typeof text !== 'string') throw missing();
		return new Response(text, { headers: { 'content-type': 'application/octet-stream' } });
	}
	if (what !== 'console')
		return new Response('PK sample', { headers: { 'content-type': 'application/zip' } });
	const { lines, listeners } = fleet();
	const heard = listeners.get(id) ?? new Set();
	listeners.set(id, heard);
	let hear: (line: string) => void;
	const body = new ReadableStream<string>({
		start(c) {
			hear = (line) => c.enqueue(`data: ${line}\n\n`);
			// Even a server that said nothing yet has a console that is open.
			c.enqueue(': open\n\n');
			lines.get(id)?.forEach(hear);
			heard.add(hear);
		},
		cancel: () => void heard.delete(hear)
	});
	return new Response(body.pipeThrough(new TextEncoderStream()), {
		headers: { 'content-type': 'text/event-stream' }
	});
}

export async function handle(request: Request): Promise<Response> {
	const url = new URL(request.url);
	const session = /(?:^|;\s*)__Host-session=([^;]*)/.exec(request.headers.get('cookie') ?? '')?.[1] ?? '';
	const [username, step] = session.split('.');
	const viewer = db.users.find((u) => u.username === username);
	const headers = new Headers();
	try {
		const special =
			(await hosted(request, url, step ? undefined : viewer)) ?? (await other(request, url, viewer));
		if (special) return special;
		table ??= Object.entries(routes)
			.sort(([a], [b]) => holes(a) - holes(b))
			.map(([route, answer]) => {
				const [method, path] = route.split(' ') as [string, string];
				return [method, new RegExp(`^${path.replace(/\{[^}]+\}/g, '([^/]+)')}$`), answer];
			});
		for (const [method, path, answer] of table) {
			const match = method === request.method && path.exec(url.pathname);
			if (!match) continue;
			// A file as it is: its own type, or the one fleet.ts sends it with.
			const picture = /^(image\/|application\/octet-stream)/.test(request.headers.get('content-type') ?? '');
			const text = picture ? '' : await request.text();
			const result = answer({
				...{ query: url.searchParams, ids: match.slice(1).map(decodeURIComponent), origin: url.origin },
				body: picture ? new Uint8Array(await request.arrayBuffer()) : text ? JSON.parse(text) : undefined,
				viewer: step ? undefined : viewer,
				owesCode: !!step && !!viewer,
				...(step && url.pathname === '/v1/auth/mfa' && { viewer }),
				setSession: (value) => headers.append('set-cookie', cookie(value)),
				user: () => {
					check(viewer && !step, 'unauthenticated', 'sign in first', 401);
					return viewer;
				}
			});
			if (method !== 'GET') announce();
			if (result === undefined) return new Response(null, { status: 204, headers });
			return Response.json(result, { headers });
		}
		throw missing();
	} catch (cause) {
		if (!(cause instanceof Refusal)) throw cause;
		const { status, code, message } = cause;
		return Response.json(
			{ title: code, status, code, detail: message },
			{ status, headers: { 'content-type': 'application/problem+json' } }
		);
	}
}

/** Listens on a free port of this computer only. */
export async function start() {
	const server = createServer(async (req, res) => {
		try {
			const body = req.method === 'GET' || req.method === 'HEAD' ? undefined : Readable.toWeb(req);
			const init = {
				method: req.method,
				headers: req.headers as Record<string, string>,
				body,
				duplex: 'half'
			};
			const response = await handle(new Request(`${origin}${req.url}`, init as RequestInit));
			res.writeHead(response.status, Object.fromEntries(response.headers));
			if (response.headers.get('content-type') !== 'text/event-stream')
				return res.end(Buffer.from(await response.arrayBuffer()));
			const news = Readable.fromWeb(response.body as unknown as Parameters<typeof Readable.fromWeb>[0]);
			res.on('close', () => news.destroy());
			news.on('error', () => {}).pipe(res);
		} catch (cause) {
			console.error('sample data', cause);
			res.writeHead(500).end();
		}
	});
	// The WebSocket at /v1/live. What a page asks for is not looked at: it hears of everything.
	server.on('upgrade', (req, socket) => {
		if (req.url !== '/v1/live') return socket.destroy();
		const proof = createHash('sha1')
			.update(`${req.headers['sec-websocket-key']}258EAFA5-E914-47DA-95CA-C5AB0DC85B11`)
			.digest('base64');
		socket.write(
			`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${proof}\r\n\r\n`
		);
		looking.add(socket);
		// 8 is the page that leaves.
		socket.on('data', (frame: Buffer) => (frame[0]! & 15) === 8 && socket.end());
		socket.on('error', () => socket.destroy()).on('close', () => looking.delete(socket));
	});
	await new Promise<void>((resolve, reject) => {
		server.once('error', reject);
		server.listen(0, '127.0.0.1', resolve);
	});
	// Vite decides how long the process lives.
	server.unref();
	const origin = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
	return { origin, stop: () => server.close() };
}

// Friends of whoever looks: one is here, one is away, one asks. Kept as long as the server runs.
type Friend = Items<'/v1/me/friends'>;
const friendships = new WeakMap<Data, Map<string, Friend[]>>();
const blocks = new Map<string, Set<string>>();
const privacy = new Map<string, 'everyone' | 'friends_of_friends' | 'nobody'>();
const away = { online: false, playing: '', code: '', nickname: '', last_seen: null };
function friendsOf(call: Pick<Call, 'user'>) {
	const me = call.user().id;
	const all = friendships.get(db) ?? new Map<string, Friend[]>();
	friendships.set(db, all);
	let mine = all.get(me);
	if (!mine) {
		const here = { online: true, playing: 'Cozy Caves — 1.21.4', code: 'SAMPLE42' };
		mine = (
			[
				{ user_id: person('maple').id, state: 'friend', ...away, ...here },
				{ user_id: person('rowan').id, state: 'asks', ...away }
			] satisfies Friend[]
		).filter((f) => f.user_id !== me);
		all.set(me, mine);
	}
	return mine;
}
const blockedBy = (call: Pick<Call, 'user'>) => {
	const me = call.user().id;
	const set = blocks.get(me) ?? new Set<string>();
	blocks.set(me, set);
	return set;
};
const part = (call: Pick<Call, 'user'>, other: string) => {
	const mine = friendsOf(call);
	const at = mine.findIndex((f) => f.user_id === other);
	if (at >= 0) mine.splice(at, 1);
};
on('GET', '/v1/me/friends', (call) => ({ items: friendsOf(call), next_cursor: null }));
on('PUT', '/v1/me/friends/{id}', (call) => {
	const mine = friendsOf(call);
	const other = person(call.ids[0]!).id;
	check(other !== call.user().id, 'invalid_friend', 'you cannot be your own friend here');
	check(!blockedBy(call).has(other), 'blocked', 'unblock them first', 409);
	const known = mine.find((f) => f.user_id === other);
	if (known?.state === 'asks') known.state = 'friend';
	else if (!known) mine.push({ user_id: other, state: 'asked', ...away });
});
on('DELETE', '/v1/me/friends/{id}', (call) => part(call, call.ids[0]!));
on('PUT', '/v1/me/friends/{id}/note', (call) => {
	const known = friendsOf(call).find((f) => f.user_id === call.ids[0]);
	if (known) known.nickname = call.body.nickname;
});
on('POST', '/v1/me/friends/{id}/invite', () => {});
on('GET', '/v1/me/blocks', (call) => ({
	items: [...blockedBy(call)].map((user_id) => ({ user_id })),
	next_cursor: null
}));
on('PUT', '/v1/me/blocks/{id}', (call) => {
	blockedBy(call).add(person(call.ids[0]!).id);
	part(call, call.ids[0]!);
});
on('DELETE', '/v1/me/blocks/{id}', (call) => void blockedBy(call).delete(call.ids[0]!));
on('GET', '/v1/me/friend-settings', (call) => ({ requests: privacy.get(call.user().id) ?? 'everyone' }));
on('PUT', '/v1/me/friend-settings', (call) => void privacy.set(call.user().id, call.body.requests));
on('GET', '/v1/me/friend-invite', (call) => (call.user(), { code: 'SAMPLEINVITE' }));
on('DELETE', '/v1/me/friend-invite', (call) => void call.user());
on('GET', '/v1/friend-invites/{code}', (call) => (call.user(), { user_id: person('juniper').id }));
on('POST', '/v1/friend-invites/{code}', (call) => {
	friendsOf(call).push({ user_id: person('juniper').id, state: 'friend', ...away });
});
on('GET', '/v1/me/user-suggestions', (call) => {
	call.user();
	const q = (call.query.get('q') ?? '').toLowerCase();
	return {
		items: db.users
			.filter((u) => u.username.toLowerCase().startsWith(q))
			.slice(0, 6)
			.map((u) => profile(u)),
		next_cursor: null
	};
});
