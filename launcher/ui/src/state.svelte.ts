import {
	api,
	type AuthMode,
	type Crash,
	type Instance,
	type Job,
	type Joining,
	type Kind,
	type Lease,
	type Me,
	type Saved,
	type Newer,
	type Players,
	type At,
	type Settings,
	type Source,
	type Tag
} from './api.ts';
import { untrack } from 'svelte';
import { hear } from '#web/lib/live.ts';
import { toast } from '#web/lib/toast.svelte.ts';
import { open, type SiteView } from './kit/pages.svelte.ts';
import { aboutLease, invited, invitedWorld, linked, playing, type Sample } from './words.ts';

export type View =
	| { page: 'home' | 'friends' | 'skins' | 'settings' }
	| { page: 'discover'; kind?: Kind | null; into?: string; words?: string | undefined }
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

/** What somebody wants to play: an instance, perhaps with a world of it, or a server on ModKitsu by its code. */
export type ToServer = {
	code: string;
	/** Whether only accounts of Microsoft get in, where that is known. */
	microsoft?: boolean;
	/** The mods that no site knows and that the person wants all the same. */
	trusted?: string[];
};
export type To = { id: string; world?: string } | ToServer;

export const app = $state({
	views: [{ page: 'home' }] as View[],
	settings: { theme: 'system', tray: true, hide_in_game: true, renew: true, discord: true } as Settings,
	discord: false,
	version: '',
	os: '',
	site: '',
	instances: null as Instance[] | null,
	players: null as Players | null,
	/** Until when ModKitsu signed for the offline name. */
	lease: null as Lease | null,
	me: undefined as Me | null | undefined,
	/** Every ModKitsu account signed in here. */
	accounts: [] as Saved[],
	/** Of a world that a link led to; the dialog to join it is open while there is one. */
	joinCode: '',
	unread: 0,
	/** The site wants a code before it shows what is one's own. */
	owesCode: false,
	/** What is to be played as soon as there is an account for it. */
	asks: null as To | null,
	/** What a server needs an answer for before it can be joined. */
	joining: null as (Joining & { to: ToServer }) | null,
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
/** Pages that may want to hold somebody back, such as over what is not saved. */
export const leaving = new Set<() => boolean>();
/** Whether what is seen may be left. */
export const free = () => [...leaving].every((may) => may());
export const go = (next: View) => void (free() && show(next));
/** As `go`, for who has asked already. */
export function show(next: View) {
	// From the sidebar one starts anew; there is nothing to go back to.
	if (
		['home', 'friends', 'skins', 'settings'].includes(next.page) ||
		(next.page === 'discover' && !next.into)
	)
		app.views = [next];
	else app.views.push(next);
}
export const back = () => app.views.length > 1 && free() && app.views.pop();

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

/** Replaces the launcher by the newer one. A build without a key for this can only say where it is. */
export const renew = () =>
	act('renew', () =>
		app.newer?.installs ? api.renew() : api.openPage({ url: 'https://modkitsu.com/launcher' })
	);

/** Signs in with Microsoft, in the browser. The new account is the one that plays. */
export const microsoft = () => act('sign in', async () => (app.players = await api.signIn()));
/** Uses this account from now on; null is the one of ModKitsu, which only plays offline. */
export const refresh = () =>
	api.refreshAccount().then(
		(players) => (app.players = players),
		(cause) => console.warn(cause)
	);
export const choose = (uuid: string | null) =>
	act('account', async () => (app.players = await api.chooseAccount({ uuid })));

export const lookAtLease = async () => void (app.lease = await api.offlineLease());
/** Whether the button can be offered. The launcher itself looks again before it starts the game. */
export const playsOffline = () => aboutLease(app.lease).valid && !!app.players?.all.length;

/** With which account it is played, or nothing, and then the person is asked. */
async function mode(to: To): Promise<AuthMode | undefined> {
	if (!app.players || app.players.active) return 'microsoft';
	await lookAtLease();
	const server = 'code' in to;
	if (playsOffline() && !(server && to.microsoft)) return 'offline';
	if (app.players.demo && !server) return 'demo';
	app.problem = '';
	app.asks = to;
}

export async function play(id: string, world?: string) {
	const server = instanceOf(id)?.server;
	// Only the launcher can open the way to it, so its instance starts there.
	if (server?.code && !world) return joinServer({ code: server.code });
	const as = await mode({ id, world });
	if (!as) return;
	await act(`play ${id}`, async () => {
		await api.play({ id, mode: as, world });
		await reload();
	});
}

/** Plays on a server, in an instance that is only for it. */
export async function joinServer(to: ToServer) {
	const as = await mode(to);
	if (!as) return;
	await act('join', async () => {
		const answer = await api.joinServer({ code: to.code, mode: as, trusted: to.trusted ?? [] });
		await reload();
		if (answer.strangers.length || answer.by_hand.length) app.joining = { ...answer, to };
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
		const server = now.link && invited(now.link);
		if (server) void open(server);
		const world = now.link && invitedWorld(now.link);
		if (world) app.joinCode = world;
		const shortcut = now.link && playing(now.link);
		// Only a shortcut that the launcher made knows the key: a page of the web cannot start a game.
		if (shortcut && (await api.mayPlay(shortcut))) {
			await reload();
			go({ page: 'instance', id: shortcut.id });
			if (!(shortcut.id in app.games)) void play(shortcut.id);
		}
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
	({
		version: app.version,
		os: app.os,
		site: app.site,
		settings: app.settings,
		discord: app.discord
	} = about);
	wake();
	// Without a connection, or while GitHub is down, this one goes on.
	let looked = 0;
	const newer = () => {
		looked = Date.now();
		return api
			.newer()
			.then((found) => (app.newer = found ?? app.newer))
			.catch(console.warn);
	};
	void newer().then(() => {
		// Only now, when nothing was begun yet: it starts the launcher again. One that somebody built is theirs.
		const idle = !app.job && !Object.keys(app.busy).length;
		if (app.newer?.installs && app.settings.renew && about.version !== '0.1.0' && idle) void renew();
	});
	// It may stay in the tray for days. The site tells of a release (kit of web/src/lib/live.ts); should it
	// not, this finds out by itself. Then the button says so.
	hear((topic, data) => {
		const { version } = data as { version?: string };
		if (topic === 'launcher' && version && version !== about.version && version !== app.newer?.version)
			void newer().then(() => app.newer && toast(`ModKitsu ${app.newer.version} is ready to install`));
	});
	const perhaps = () => {
		if (Date.now() - looked > 3600_000) void newer();
	};
	setInterval(perhaps, 600_000);
	window.addEventListener('focus', perhaps);
	await Promise.all([
		reload(),
		api.accounts().then((players) => {
			app.players = players;
			// Its picture or skin may be new. Without a connection all stays.
			if (players.active) refresh();
		}),
		lookAtLease(),
		// Without a connection nobody is signed in to the site, and all else works.
		lookAtAccounts()
	]);
}

/** Who is signed in to ModKitsu, the one in use and those who wait. */
export async function lookAtAccounts() {
	// Without a connection nobody is signed in to the site, and all else works.
	app.me = await api.me().catch(() => null);
	app.accounts = await api.modkitsuAccounts().catch(() => []);
}
