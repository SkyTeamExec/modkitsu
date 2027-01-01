import { Channel, invoke } from '@tauri-apps/api/core';
import { remember } from './remember.ts';

// What app/src/commands.rs answers.
export type Source = 'modkitsu' | 'modrinth' | 'curseforge';
export type At = { source: Source; id: string };
export type Kind = 'mod' | 'plugin' | 'modpack' | 'resourcepack' | 'datapack' | 'shader';
export type Loader = 'vanilla' | 'fabric' | 'quilt' | 'neoforge' | 'forge';
export type Theme = 'system' | 'light' | 'dark';
export type Settings = {
	theme: Theme;
	tray: boolean;
	hide_in_game: boolean;
	renew: boolean;
	discord: boolean;
	appear: boolean;
	notify: boolean;
};
export type About = {
	version: string;
	os: 'windows' | 'osx' | 'linux';
	/** Where ModKitsu is. */
	site: string;
	settings: Settings;
	/** Whether this build can tell Discord what is played. */
	discord: boolean;
};
export type Job = {
	title: string;
	instance: string | null;
	stage: string;
	done: number;
	total: number;
};
export type Crash = { instance: string; name: string; words: string | null };
export type Status = {
	job: Job | null;
	games: [id: string, started: number][];
	crash: Crash | null;
	link: string | null;
};
export type Version = { id: string; kind: string; released: string };
export type Versions = {
	latest: { release: string; snapshot: string };
	versions: Version[];
	offline: boolean;
};
export type Build = { version: string; stable: boolean };
export type Item = {
	sha512: string;
	kind: Kind;
	file: string;
	on: boolean;
	title: string;
	number: string;
	icon: string;
	source: Source | null;
	project: string | null;
	release: string | null;
	marks: string[];
	/** Left out of updates. */
	pinned: boolean;
};
/** A search for the mod that breaks the game, as in core/src/local.rs. */
export type Bisect = { suspects: string[]; trying: string[]; found: string | null };
export type Friend = {
	user_id: string;
	name: string;
	state: 'friend' | 'asked' | 'asks';
	online: boolean;
	playing: string;
	code: string;
	nickname: string;
	last_seen: string | null;
	/** The id of the ModKitsu account that knows them. */
	via: string;
};
/** Added in the game, read from a Microsoft account. */
export type GameFriend = { uuid: string; name: string; via: string };
export type Screenshot = { name: string; taken: number };
/** A shared instance, as core/src/share.rs reads it. */
export type Shared = {
	id: string;
	code: string;
	name: string;
	game: string;
	loader: Loader;
	revision: number;
};
export type Offer = {
	entry: Shared;
	contents: { options: string; items: { title: string }[]; missing: string[] };
	mine: boolean;
};
export type Instance = {
	id: string;
	name: string;
	icon: string;
	/** One of the person's own, as a data: address, that goes before `icon`. */
	picture: string;
	game: string;
	loader: Loader;
	build: string | null;
	installed: boolean;
	memory: number | null;
	java_args: string;
	java: string | null;
	size: [number, number] | null;
	created: number;
	played: number | null;
	played_seconds: number;
	items: Item[];
	group: string;
	/** The shared instance it was copied from, or is shared as. */
	share: { id: string; code: string; revision: number; mine: boolean } | null;
	gamemode: boolean;
	mangohud: boolean;
	pack: {
		source: Source;
		project: string;
		release: string;
		number: string;
	} | null;
	/** The server it is for. */
	server: { id: string; code: string; address: string } | null;
};
export type Project = {
	source: Source;
	id: string;
	slug: string;
	kind: Kind | null;
	title: string;
	summary: string;
	icon: string;
	downloads: number;
	updated: string;
	/** Safe HTML, only of a single one. */
	html: string;
	authors: string[];
	categories: string[];
	followers: number;
	loaders: string[];
	about: {
		games: string[];
		published: string;
		license: string;
		license_url: string;
		client: string;
		server: string;
		links: Record<string, string>;
		gallery: { url: string; title: string; description: string }[];
	};
	page: string;
	/** The same project elsewhere shares one of these. */
	marks: string[];
	/** Everywhere it is, this one first. */
	sources: At[];
};
export type Found = { items: Project[]; more: boolean; next: string; away: Source[] };
export type Release = {
	source: Source;
	id: string;
	project: string;
	number: string;
	channel: string;
	published: string;
	changelog: string;
	games: string[];
	loaders: string[];
	needs: {
		project: string;
		version: string | null;
		required: boolean;
		incompatible: boolean;
	}[];
};
export type Tag = {
	kind: string;
	id: string;
	name: string;
	icon: string;
	heading: string;
	types: string[];
};
export type Update = { file: string; release: Release };
export type Query = {
	words: string;
	source: Source | null;
	/** Null for everything. */
	kind: Kind | null;
	game: string | null;
	loaders: string[];
	categories: string[];
	sort: 'relevance' | 'downloads' | 'updated';
	page: number;
	/** Where the page before ended, for an order all sites share. */
	after: string;
};
export type World = { folder: string; played: number };
/** One of Microsoft that owns the game. */
export type Account = {
	uuid: string;
	name: string;
	skin: string;
	slim: boolean;
	/** Of the Xbox profile, empty if there is none to see. */
	picture: string;
	capes: { id: string; name: string; url: string; active: boolean }[];
};
/** The word of ModKitsu for the offline name, as in core/src/offline.rs. No state means there is none yet. */
export type Lease = {
	state: 'valid' | 'expired' | 'account_mismatch' | 'invalid_signature' | null;
	handle: string | null;
	/** In seconds. */
	expires_at: number | null;
};
/** Online with Microsoft, offline with the name of ModKitsu, or the demo in builds for trying. */
export type AuthMode = 'microsoft' | 'offline' | 'demo';
/** A mod that needs a word from the person before somebody can join, as in core/src/server.rs. */
type Asks = { file: string; title: string; size: number; sha512: string; source: string; project: string };
/** What stands between somebody and a server. Nothing of it means that the game started. */
export type Joining = { instance: string | null; strangers: Asks[]; by_hand: Asks[] };
export type Players = {
	ready: boolean;
	demo: boolean;
	active: string | null;
	all: Account[];
};
/** A ModKitsu account that is signed in here. */
export type Saved = Me & { active: boolean };
export type Me = {
	id: string;
	username: string;
	display_name: string;
	avatar_url: string;
	/** Until then the user name stays. */
	rename_after: string | null;
};
/** What the pages of the site ask of its API, as in core/src/modkitsu.rs. */
export type Asked = {
	method: string;
	path: string;
	query: string;
	kind: string;
	body: number[];
};
export type Setup = { version: string; folder: string; there: boolean };
export type Newer = { version: string; installs: boolean };
export type Skin = {
	id: string;
	name: string;
	slim: boolean;
	edition: 'java' | 'bedrock';
	active: boolean;
	url: string;
};

const ask =
	<Answer, Asked extends object | void = void>(command: string) =>
	(asked: Asked) =>
		invoke<Answer>(command, (asked ?? undefined) as Record<string, unknown> | undefined);

type One = { id: string };
type OfFile = One & { kind: Kind; file: string };
type OfProject = { source: Source; project: string; release?: string };
type OfVersion = { game: string; loader: Loader; build: string | null };
export type Options = Pick<
	Instance,
	'name' | 'memory' | 'java_args' | 'java' | 'size' | 'picture' | 'group' | 'gamemode' | 'mangohud'
>;

export const api = {
	about: ask<About>('about'),
	newer: ask<Newer | null>('newer'),
	renew: ask<void>('renew'),
	setSettings: ask<void, { settings: Settings }>('set_settings'),
	status: ask<Status>('status'),
	stopJob: ask<void>('stop_job'),
	openPage: ask<void, { url: string }>('open_page'),
	openPayment: ask<void, { url: string }>('open_payment'),
	openBedrock: ask<void>('open_bedrock'),
	versions: ask<Versions>('versions_of_game'),
	builds: ask<Build[], { loader: Loader; game: string }>('builds'),
	instances: ask<Instance[]>('instances'),
	instance: ask<Instance, One>('instance'),
	create: ask<Instance, OfVersion & { name: string }>('create'),
	change: ask<Instance, One & { options: Options }>('change'),
	delete: ask<void, One>('delete'),
	moveTo: ask<Instance, One & OfVersion>('move_to'),
	install: ask<Instance, One & { repair: boolean }>('install'),
	play: ask<void, One & { mode: AuthMode; world?: string }>('play'),
	joinServer: ask<Joining, { code: string; mode: AuthMode; trusted: string[] }>('join_server'),
	stopGame: ask<void, One>('stop_game'),
	switch: ask<Instance, OfFile & { on: boolean }>('switch'),
	remove: ask<Instance, OfFile>('remove'),
	add: ask<Instance, One & OfProject>('add'),
	addFiles: ask<Instance | null, One & { kind: Kind }>('add_files'),
	/** Asks where files are from that came into its folders without the launcher. */
	recognise: ask<Instance, One>('recognise'),
	/** Puts a file where its content belongs; a world gets the name that is free. */
	dropFile: (id: string, name: string, file: ArrayBuffer) =>
		invoke<{ file: Kind } | { world: string }>('drop_file', file, {
			headers: { about: String(new URLSearchParams({ id, name })) }
		}),
	/** Makes an instance out of a modpack. */
	dropPack: (file: ArrayBuffer) => invoke<Instance>('drop_pack', file),
	pin: ask<Instance, OfFile & { pinned: boolean }>('pin'),
	duplicate: ask<Instance, One>('duplicate'),
	/** Asks for the folder of an instance of another launcher. */
	bring: ask<Instance | null>('bring'),
	restorePoints: ask<number[], One>('restore_points'),
	restore: ask<Instance, One & { at: number }>('restore'),
	bisect: ask<Bisect | null, One>('bisect'),
	bisectStart: ask<Bisect, One>('bisect_start'),
	bisectAnswer: ask<Bisect, One & { breaks: boolean }>('bisect_answer'),
	bisectStop: ask<void, One>('bisect_stop'),
	screenshots: ask<Screenshot[], One>('screenshots'),
	screenshot: ask<ArrayBuffer, One & { name: string }>('screenshot'),
	removeScreenshot: ask<void, One & { name: string }>('remove_screenshot'),
	/** Puts a shortcut on the desktop, and says where. */
	shortcut: ask<string, One>('shortcut'),
	/** Whether the key of a link to play is that of the instance. */
	mayPlay: ask<boolean, One & { key: string }>('may_play'),
	friends: ask<Friend[]>('friends'),
	gameFriends: ask<GameFriend[]>('game_friends'),
	befriend: ask<void, { name: string; via?: string }>('befriend'),
	unfriend: ask<void, { id: string; via?: string }>('unfriend'),
	myWorld: ask<string | null>('my_world'),
	inviteFriend: ask<void, { id: string; via?: string }>('invite_friend'),
	worldOpen: ask<string, One>('world_open'),
	worldCode: ask<string | null, One>('world_code'),
	worldClose: ask<void, One>('world_close'),
	worldJoin: ask<void, One & { code: string; mode: AuthMode }>('world_join'),
	share: ask<Instance, One>('share'),
	unshare: ask<Instance, One>('unshare'),
	myShared: ask<Shared[]>('my_shared'),
	shared: ask<Offer, { code: string }>('shared'),
	/** Makes an instance of a code, or brings one that was made of it up to date. */
	adopt: ask<Instance, { code: string; into?: string }>('adopt'),
	updates: ask<Update[], One>('updates'),
	update: ask<Instance, One & { files?: string[] }>('update'),
	search: remember(ask<Found, { query: Query }>('search')),
	project: remember(ask<Project, One & { source: Source }>('project')),
	brief: remember(ask<Project, One & { source: Source }>('brief')),
	tags: ask<Tag[]>('tags'),
	releases: remember(ask<Release[], { source: Source; project: string }>('releases')),
	installPack: ask<Instance, OfProject>('install_pack'),
	/** Saves the file of a release and says where; null if the person changed their mind. */
	saveRelease: ask<string | null, { source: Source; release: string }>('save_release'),
	import: ask<Instance | null>('import'),
	export: ask<string | null, One & { source: Source; version: string }>('export'),
	worlds: ask<World[], One>('worlds'),
	backUp: ask<void, One>('back_up'),
	/** Takes over the keys of another instance, and says how many. */
	copyKeys: ask<number, One & { from: string }>('copy_keys'),
	logs: ask<string[], One>('logs'),
	log: ask<string, One & { name: string }>('log'),
	openFolder: ask<void, One & { folder: string }>('open_folder'),
	accounts: ask<Players>('accounts'),
	signIn: ask<Players>('sign_in'),
	refreshAccount: ask<Players>('refresh_account'),
	/** Without one it is the account of ModKitsu. */
	chooseAccount: ask<Players, { uuid: string | null }>('choose_account'),
	forgetAccount: ask<Players, { uuid: string }>('forget_account'),
	offlineLease: ask<Lease>('get_offline_lease_status'),
	syncOfflineIdentity: ask<Lease>('sync_offline_identity'),
	wearInGame: ask<Account, { png: number[]; slim: boolean }>('wear_in_game'),
	/** One that Mojang gave to the account that plays, or none. */
	capeInGame: ask<Players, { id: string | null }>('cape_in_game'),
	skinPicture: ask<ArrayBuffer, { url: string }>('skin_picture'),
	me: ask<Me | null>('me'),
	modkitsuSignIn: ask<Me>('modkitsu_sign_in'),
	modkitsuSignOut: ask<void>('modkitsu_sign_out'),
	modkitsuAccounts: ask<Saved[]>('modkitsu_accounts'),
	modkitsuSwitch: ask<void, { id: string }>('modkitsu_switch'),
	ask: ask<{ status: number; body: string }, { of: Asked }>('ask'),
	/** Sends a file of a project to the address the site gave for it. */
	sendFile: (to: string, file: ArrayBuffer) => invoke<void>('send_file', file, { headers: { to } }),
	/** Tells what a server writes, as app/src/commands.rs says. A higher turn, or no server, ends the last one. */
	console: (turn: number, server: string | null, tell: (lines: string[]) => void) => {
		const lines = new Channel<string[]>();
		lines.onmessage = tell;
		return invoke<void>('console', { turn, server, lines });
	},
	live: (turn: number, on: boolean, tell: (lines: string[]) => void) => {
		const lines = new Channel<string[]>();
		lines.onmessage = tell;
		return invoke<number>('live', { turn, on, lines });
	},
	askLive: ask<void, { what: string }>('ask_live'),
	serverFile: ask<ArrayBuffer, { server: string; query: string }>('server_file'),
	putServerFile: (server: string, query: string, file: ArrayBuffer) =>
		invoke<void>('put_server_file', file, { headers: { server, query } }),
	/** False if the person changed their mind. */
	saveServerFile: ask<boolean, { server: string; query: string; snapshot?: string; name: string }>(
		'save_server_file'
	),
	skins: ask<Skin[]>('skins'),
	addSkin: ask<void, { name: string; slim: boolean; edition: string; png: number[] }>('add_skin'),
	/** What a player of Java Edition wears, from Mojang. */
	playerSkin: ask<{ name: string; slim: boolean; url: string }, { name: string }>('player_skin'),
	/** Writes it where the person says; false if they changed their mind. */
	saveSkin: ask<boolean, { name: string; png: number[] }>('save_skin'),
	wear: ask<void, One>('wear'),
	deleteSkin: ask<void, One>('delete_skin')
};

// What app/src/setup.rs answers, only to the page of the installer.
export const setup = {
	about: ask<Setup>('setup_about'),
	folder: ask<string | null>('setup_folder'),
	install: ask<void, { folder: string; accepted: boolean; desktop: boolean }>('setup_install'),
	open: ask<void, { folder: string }>('setup_open')
};
