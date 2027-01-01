// The pages of web/ that are about one's own things, run here as they are: their loaders and actions ask
// the API through bridge.ts, and Site.svelte shows them. So they are written once and look the same.
import { api } from '../api.ts';
import { act, app, free, lookAtAccounts, show, view } from '../state.svelte.ts';
import { inside } from '../words.ts';
import { Failure, HttpError, Redirect, type Data, type File, type RequestEvent } from './kit.ts';
import { above, actionOf, router } from './routes.ts';

// Left to the browser: what only administrators and moderators do, and the pages that present ModKitsu.
// The launcher has a search, a page for projects and one for skins of its own (`inside` in words.ts).
const files = import.meta.glob<File>([
	'../../../../web/src/routes/{changelog,charts,collections,dashboard,help,legal,library,logs,news,nodes,notifications,organizations,play,projects,revenue,server-list,servers,settings,users}/**/+{page,layout}{.svelte,.server.ts}',
	'../../../../web/src/routes/signin/2fa/+page{.svelte,.server.ts}',
	'../../../../web/src/routes/+layout.server.ts',
	'!../../../../web/src/routes/settings/skins/*'
]);
const base = '../../../../web/src/routes';
const seasons = import.meta.glob<{ season: { forget: () => void } }>(
	'../../../../web/src/lib/server/season.ts'
);
const file = (path: string) => files[base + path]?.();
const match = router([
	...new Set(Object.keys(files).flatMap((name) => /routes(\/.*)\/\+page\./.exec(name)?.[1] ?? []))
]);
/** Whether an address of the site is a page here. */
const has = (path: string) => {
	const dir = match(path)?.dir;
	return !!dir && `${base}${dir}/+page.svelte` in files;
};

/** What somebody stays at while they go from one part to another: a server with its tabs, the settings. */
export function placeOf(path: string) {
	const found = match(path);
	if (!found) return path;
	const kept = above(found.dir)
		.slice(1)
		.find((dir) => `${base}${dir}/+layout.svelte` in files);
	return path
		.split('/')
		.slice(0, (kept ?? found.dir).split('/').length)
		.join('/');
}

export type Shown = {
	/** Where it is on the site. */
	url: string;
	params: Record<string, string>;
	/** The layouts and the page in them, each with the data down to it. */
	parts: { part: NonNullable<File['default']>; data: Data }[];
	data: Data;
	form?: unknown;
	status: number;
};
/** A page of the site among the views of the launcher. */
export class SiteView {
	readonly page = 'site';
	/** What it shows, as it came: nothing in it is watched. */
	shown = $state.raw<Shown>();
	url = $state('');
	constructor(url: string) {
		this.url = url;
	}
}

const kit = $state({ waiting: 0 });
/** What the root layout of the site loads: who it is, the lists and the season. */
let root = $state.raw<Data>({});
/** What was seen last, so that nothing goes blank while the next loads. */
let last = $state.raw<Shown>();
export const forget = () => (last = undefined);
export const waiting = () => kit.waiting > 0;
export const shown = () => {
	const now = view();
	return now.page === 'site' ? (now.shown ?? last) : undefined;
};
/** `page` of $app/state. */
export const page = {
	get url() {
		return new URL(shown()?.url ?? '/', app.site || location.origin);
	},
	get data() {
		// eslint-disable-next-line @typescript-eslint/no-explicit-any -- each page knows its own
		return { season: 'none', loaders: [], categories: [], ...root, ...shown()?.data } as any;
	},
	get params() {
		return shown()?.params ?? {};
	},
	get form() {
		return shown()?.form;
	},
	get status() {
		return shown()?.status ?? 200;
	}
};

const event = (url: URL, more: Partial<RequestEvent>): RequestEvent => ({
	...{ url, params: {}, locals: {} },
	// It counts as no visit: the site knows nothing of who looks here.
	request: { method: 'GET', headers: new Headers({ 'x-refresh': '1' }) } as Request,
	// Only Rust knows the session, and adds it.
	cookies: {
		get: (name) => (name === '__Host-session' && app.me ? 'kept by Rust' : undefined),
		set: () => {}
	},
	getClientAddress: () => '',
	setHeaders: () => {},
	parent: async () => ({}),
	...more
});

/** Learns again who it is and what the site is dressed as. */
export async function reloadRoot() {
	// What all pages share for half a minute on the site would be old news here.
	for (const load of Object.values(seasons)) (await load()).season.forget();
	const { load } = (await file('/+layout.server.ts'))!;
	root = (await load!(event(new URL(app.site), {}))) ?? {};
	app.owesCode = !!root.owesCode;
	app.unread = Number(root.unread ?? 0);
	if (root.user && app.me) Object.assign(app.me, root.user);
	// Signed out on the site, or the account is gone. Without a connection it stays.
	else if (app.me && !app.owesCode) app.me = await api.me().catch(() => app.me);
}
const settle = () => reloadRoot().catch((cause) => console.warn(cause));

async function run(url: URL): Promise<Shown> {
	const found = has(url.pathname) && match(url.pathname);
	if (!found) throw new HttpError(404, 'Not found');
	const { dir, params } = found;
	const locals = {};
	const layers: [svelte: string, server: string][] = above(dir)
		// That one is loaded once for all pages.
		.slice(1)
		.map((at) => [`${at}/+layout.svelte`, `${at}/+layout.server.ts`]);
	layers.push([`${dir}/+page.svelte`, `${dir}/+page.server.ts`]);
	const given: Promise<Data>[] = [];
	const upTo = async (n: number): Promise<Data> =>
		Object.assign({ ...root }, ...(await Promise.all(given.slice(0, n))));
	for (const [n, [, server]] of layers.entries())
		given.push(
			(async () => {
				const load = (await file(server))?.load;
				return (await load?.(event(url, { params, locals, parent: () => upTo(n) }))) ?? {};
			})()
		);
	const parts = await Promise.all(
		layers.map(async ([svelte], n) => {
			const [part, data] = await Promise.all([file(svelte), upTo(n + 1)]);
			return part && { part: part.default!, data };
		})
	);
	const data = await upTo(layers.length);
	return { url: url.href, params, parts: parts.filter((p) => !!p), data, status: 200 };
}

const statusOf = (cause: unknown) => (cause instanceof HttpError ? cause.status : 500);
const failed = (url: string, status: number): Shown => ({
	...{ url: new URL(url, app.site).href, params: {}, parts: [], data: {}, status }
});
/** Who wants to know when another page is there. */
export const arrivals = new Set<() => void>();
/** Loads what a view shows. A page that is there already stays if that fails. */
export async function fill(now: SiteView, form?: unknown) {
	const { url } = now;
	const first = now.shown?.url !== new URL(url, app.site).href;
	kit.waiting++;
	try {
		const next = await run(new URL(url, app.site));
		// Somebody went on before it came.
		if (now.url !== url) return;
		now.shown = { ...next, form };
	} catch (cause) {
		if (now.url !== url) return;
		if (cause instanceof Redirect) return void lead(cause.location, now);
		if (!(cause instanceof HttpError)) console.error(cause);
		const status = statusOf(cause);
		if (first || !now.shown?.parts.length || status < 500) now.shown = failed(now.url, status);
	} finally {
		kit.waiting--;
		if (now.shown && view() === now) last = now.shown;
	}
	if (first && view() === now) for (const heard of arrivals) heard();
}

/** Goes on elsewhere, in place of `from` if that is still what is seen. */
function lead(to: string, from?: SiteView) {
	const url = new URL(to, page.url);
	if (url.pathname === '/signin') {
		// The site knows no session of this launcher any more, or never did.
		app.me = null;
		if (from) from.shown = failed(from.url, 401);
	} else if (!from || view() === from) open(url.href, { replace: !!from });
}

/** Shows what an address means: a page here, or else one in the browser. */
export async function open(to: string, { replace = false, fresh = false, reset = true } = {}) {
	const url = new URL(to, page.url);
	const ours = url.origin === new URL(app.site).origin;
	const own = ours ? inside(url) : undefined;
	if (!own && (!ours || !has(url.pathname))) return void act('page', () => api.openPage({ url: url.href }));
	if (!free()) return;
	if (own) return show(own);
	const now = view();
	const address = url.pathname + url.search;
	// The page stays and only what is new in it changes. Whoever goes from part to part does not want to
	// go back through each.
	if (now.page === 'site' && placeOf(new URL(now.url, app.site).pathname) === placeOf(url.pathname)) {
		if (fresh) app.views = [now];
		now.url = address;
		await fill(now);
		if (reset) document.querySelector('main')?.scrollTo(0, 0);
		return;
	}
	// Where somebody came from is where they go back to.
	const before = app.views.findIndex((v) => v.page === 'site' && v.url === address);
	if (fresh) app.views = [];
	else if (before >= 0) return void app.views.splice(before + 1);
	else if (replace && now.page === 'site') app.views.pop();
	show(new SiteView(address));
}

const watched = new Set<() => Promise<void>>();
/** What the layout of an address loads, now and after each change, for a page of the launcher's own. */
export function watch(path: string, tell: (data: Data) => void) {
	const { dir, params } = match(`${path}/versions`)!;
	const layout = `${above(dir).at(-2)}/+layout.server.ts`;
	let heard = true;
	const ask = async () => {
		try {
			const data = await (await file(layout))!.load!(event(new URL(path, app.site), { params }));
			if (heard && data) tell(data);
		} catch (cause) {
			console.warn(cause);
		}
	};
	watched.add(ask);
	void ask();
	return () => {
		heard = false;
		watched.delete(ask);
	};
}
/** Shows the page of the site in place of one of the launcher's own. */
export const instead = (path: string) => void app.views.splice(-1, 1, new SiteView(path));
export async function refreshAll() {
	const now = view();
	await Promise.all([
		settle(),
		now.page === 'site' && now.shown && fill(now, now.shown.form),
		...[...watched].map((ask) => ask())
	]);
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- as in SvelteKit, each form knows its own
type Said = Record<string, any>;
export type ActionResult =
	| { type: 'success'; status: number; data?: Said }
	| { type: 'failure'; status: number; data?: Said }
	| { type: 'redirect'; status: number; location: string }
	| { type: 'error'; status: number; error: unknown };

/** Does what a form asks for. */
export async function post(action: string, form: FormData): Promise<ActionResult> {
	const url = new URL(action, page.url);
	const name = actionOf(url);
	if (url.pathname === '/signin' && name === 'signout') {
		await leaveSite();
		return { type: 'redirect', status: 303, location: '/' };
	}
	// It has to begin in the browser, as the other site sends people back there.
	if (url.pathname === '/settings/accounts' && name === 'link') {
		await api.openPage({ url: new URL('/settings/accounts', app.site).href });
		window.addEventListener('focus', () => void refreshAll(), { once: true });
		return { type: 'success', status: 200 };
	}
	try {
		const found = match(url.pathname);
		const does = found && (await file(`${found.dir}/+page.server.ts`))?.actions?.[name];
		if (!does) throw new HttpError(404, 'Not found');
		const request = { method: 'POST', headers: new Headers(), formData: async () => form } as Request;
		const data = await does(event(url, { params: found.params, request }));
		if (data instanceof Failure) return { type: 'failure', status: data.status, data: data.data as Said };
		return { type: 'success', status: 200, data: (data ?? undefined) as Said | undefined };
	} catch (cause) {
		if (cause instanceof Redirect)
			return { type: 'redirect', status: cause.status, location: cause.location };
		if (!(cause instanceof HttpError)) console.error(cause);
		return { type: 'error', status: statusOf(cause), error: cause };
	}
}

/** Shows what came of a form. */
export async function applyAction(result: ActionResult) {
	const now = view();
	const from = now.page === 'site' ? now : undefined;
	if (result.type === 'redirect') {
		await settle();
		lead(result.location, from);
	} else if (from?.shown)
		from.shown =
			result.type === 'error'
				? failed(from.url, result.status)
				: { ...from.shown, status: result.status, form: result.data };
}

/** Signs in to ModKitsu, in the browser. Whoever has two-factor gives the code here. */
export const enter = () =>
	act('site', async () => {
		app.me = await api.modkitsuSignIn();
		await turned();
	});
/** Makes another account that is signed in here the one in use. */
export const switchTo = (id: string) =>
	act('site', async () => {
		await api.modkitsuSwitch({ id });
		await turned();
	});
/** Shows the page anew, as whoever is in use now. */
async function turned() {
	await lookAtAccounts();
	await settle();
	const now = view();
	if (app.owesCode) enterCode();
	else if (now.page === 'site') await fill(now);
}
export function enterCode() {
	const now = view();
	const next = now.page === 'site' ? now.url : '';
	open(`/signin/2fa${next && `?next=${encodeURIComponent(next)}`}`, { replace: true });
}
export async function leaveSite() {
	app.me = null;
	await api.modkitsuSignOut();
	// The next who waits takes over.
	await lookAtAccounts();
	await settle();
}
