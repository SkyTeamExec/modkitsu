import {
	api,
	type Crash,
	type Instance,
	type Job,
	type Kind,
	type Me,
	type Newer,
	type Players,
	type At,
	type Settings,
	type Source,
	type Tag
} from './api.ts';
import { untrack } from 'svelte';
import type { SiteView } from './kit/pages.svelte.ts';
import { linked, type Sample } from './words.ts';

export type View =
	| { page: 'home' | 'skins' | 'settings' }
	| { page: 'discover'; kind?: Kind | null; into?: string }
	| {
			page: 'project';
			source: Source;
			id: string;
			sources?: At[];
			into?: string;
	  }
	| { page: 'instance'; id: string }
	/** One of the site, as kit/pages.svelte.ts runs it. */
	| SiteView;

export const app = $state({
	views: [{ page: 'home' }] as View[],
	settings: { theme: 'system', minimise: false } as Settings,
	version: '',
	os: '',
	site: '',
	instances: null as Instance[] | null,
	players: null as Players | null,
	me: undefined as Me | null | undefined,
	unread: 0,
	/** The site wants a code before it shows what is one's own. */
	owesCode: false,
	/** What is to be played as soon as there is an account for it. */
	asks: null as { id: string; world?: string } | null,
	/** A launcher newer than this one. */
	newer: null as Newer | null,
	job: null as Job | null,
	samples: [] as Sample[],
	games: {} as Record<string, number>,
	crash: null as Crash | null,
	problem: '',
	/** What waits for an answer, by the name of the button. */
	busy: {} as Record<string, true>
});

export const view = () => app.views.at(-1)!;
export function go(next: View) {
	// From the sidebar one starts anew; there is nothing to go back to.
	if (['home', 'skins', 'settings'].includes(next.page) || (next.page === 'discover' && !next.into))
		app.views = [next];
	else app.views.push(next);
}
export const back = () => app.views.length > 1 && app.views.pop();

let asked: Promise<void> | undefined;
/** What projects can be filtered by. It hardly changes, so it is asked for once. */
export const tags = $state({
	now: [] as Tag[],
	load: () =>
		(asked ??= api.tags().then(
			(all) => void (tags.now = all),
			// Without a connection there is no search either; the next visit tries again.
			() => void (asked = undefined)
		))
});

export const instanceOf = (id: string) => app.instances?.find((i) => i.id === id);
export function keep(instance: Instance) {
	const at = app.instances?.findIndex((i) => i.id === instance.id) ?? -1;
	if (at >= 0) app.instances![at] = instance;
	else app.instances?.unshift(instance);
}
export async function reload() {
	app.instances = await api.instances();
}

/** Does something the person asked for. What goes wrong is shown, unless they stopped it. */
export async function act<T>(name: string, work: () => Promise<T>): Promise<T | undefined> {
	// Also called from effects, which are not to run again for this.
	if (untrack(() => app.busy[name])) return;
	app.busy[name] = true;
	app.problem = '';
	wake();
	try {
		return await work();
	} catch (cause) {
		if (cause !== 'Stopped.') app.problem = String(cause);
	} finally {
		delete app.busy[name];
	}
}

/** Signs in with Microsoft, in the browser. The new account is the one that plays. */
export const microsoft = () => act('sign in', async () => (app.players = await api.signIn()));
/** Takes this name at ModKitsu to play offline with; the new account is the one that plays. */
export const offline = (name: string) =>
	act('offline', async () => (app.players = await api.addOfflineAccount({ name })));
/** Uses this account from now on; null is the one of ModKitsu. */
export const choose = (uuid: string | null) =>
	act('account', async () => (app.players = await api.chooseAccount({ uuid })));

export async function play(id: string, world?: string) {
	if (app.players && !app.players.active) {
		app.problem = '';
		app.asks = { id, world };
		return;
	}
	await act(`play ${id}`, async () => {
		await api.play({ id, ...(world && { world }) });
		await reload();
	});
}

let timer: ReturnType<typeof setTimeout>;
let asking = false;
/** Looks at what the launcher does: often while it works, rarely otherwise, and hardly when nobody sees it. */
async function look() {
	clearTimeout(timer);
	if (asking) return;
	asking = true;
	try {
		const now = await api.status();
		if (now.job && now.job.title === app.job?.title && now.job.stage === app.job.stage)
			app.samples = [...app.samples.slice(-9), { at: Date.now(), done: now.job.done }];
		else app.samples = [];
		app.job = now.job;
		const ended = Object.keys(app.games).some((id) => !now.games.some(([other]) => other === id));
		app.games = Object.fromEntries(now.games);
		if (now.crash) app.crash = now.crash;
		const project = now.link && linked(now.link);
		if (project) go({ page: 'project', source: 'modkitsu', id: project });
		if (ended) await reload();
	} catch (cause) {
		console.error(cause);
	}
	asking = false;
	const works = app.job || Object.keys(app.busy).length;
	timer = setTimeout(look, works ? 500 : document.hidden ? 5000 : 2000);
}
export function wake() {
	clearTimeout(timer);
	timer = setTimeout(look, 50);
}

export async function start() {
	document.addEventListener('visibilitychange', () => document.hidden || wake());
	const about = await api.about();
	({ version: app.version, os: app.os, site: app.site, settings: app.settings } = about);
	wake();
	// Without a connection, or while GitHub is down, this one goes on.
	api.newer().then(
		(newer) => (app.newer = newer),
		(cause) => console.warn(cause)
	);
	await Promise.all([
		reload(),
		api.accounts().then((players) => (app.players = players)),
		// Without a connection nobody is signed in to the site, and all else works.
		api.me().then(
			(me) => (app.me = me),
			() => (app.me = null)
		)
	]);
}
