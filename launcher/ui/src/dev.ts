// The pages in a browser, with a launcher that only pretends: `bun run dev`, then /dev.html.
// Projects are the real ones, from the site named in SITE or else ours. None of this is in the launcher.
import { mockIPC } from '@tauri-apps/api/mocks';
import { png } from '#web/lib/skin/picture.ts';
import { foxCape } from '#web/lib/skin/skin.ts';
import type { Asked, Instance, Item, Job, Lease, Players, Project, Skin } from './api.ts';

// The one of the page goes through this file once the launcher runs.
const fetch = window.fetch.bind(window);
const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));
const item = (kind: Item['kind'], title: string, more: Partial<Item> = {}): Item => ({
	kind,
	title,
	file: `${title}.jar`,
	on: true,
	sha512: '',
	number: '1.2.3',
	icon: '',
	source: 'modrinth',
	project: title,
	release: 'r',
	marks: [],
	pinned: false,
	...more
});
const instance = (id: string, more: Partial<Instance> = {}): Instance => ({
	id,
	name: id,
	icon: '',
	picture: '',
	game: '1.21.4',
	loader: 'fabric',
	build: '0.20.1',
	installed: true,
	memory: null,
	java_args: '',
	java: null,
	size: null,
	created: 1,
	played: null,
	played_seconds: 0,
	items: [],
	group: '',
	share: null,
	gamemode: false,
	mangohud: false,
	pack: null,
	server: null,
	...more
});
const address = new URLSearchParams(location.search);
const empty = address.has('empty');
let instances = empty
	? []
	: [
			instance('Forest server', {
				group: 'With friends',
				played: Date.now() / 1000 - 7200,
				played_seconds: 12_060,
				items: [
					item('mod', 'Sodium'),
					item('mod', 'Lithium', { on: false }),
					item('mod', 'my-own-mod', {
						number: '',
						source: null,
						project: null
					}),
					item('shader', 'Some shader')
				]
			}),
			instance('Minecraft 26.4.1', {
				game: '26.4.1',
				loader: 'vanilla',
				build: null,
				installed: false
			}),
			instance('A pack with a very long name that needs two lines', {
				loader: 'neoforge'
			})
		];
let players: Players = {
	ready: true,
	demo: false,
	active: empty ? null : 'a',
	all: empty
		? []
		: [
				{
					uuid: 'a',
					name: 'KitsuneFox',
					skin: '',
					slim: false,
					picture: '',
					capes: [{ id: 'c', name: 'Sample', url: 'cape', active: false }]
				}
			]
};
let job: Job | null = null;
let games: [string, number][] = [];
let skins: Skin[] = [];
// ?lease=soon, expired, account_mismatch or invalid_signature; without it there is none yet.
const until = (hours: number) => Math.floor(Date.now() / 1000) + hours * 3600;
const wanted = address.get('lease');
let lease: Lease = {
	state: (wanted === 'soon' ? 'valid' : wanted) as Lease['state'],
	handle: wanted && ['soon', 'valid', 'expired'].includes(wanted) ? 'KitsuneFox' : null,
	expires_at: wanted === 'expired' ? until(-50) : wanted === 'soon' ? until(5) : until(24 * 7)
};
let count = 0;
const pictures = new Map<string, ArrayBuffer>();

async function site(path: string) {
	// Our own projects are the pretended ones, as their pages ask for the same.
	const own = /^modkitsu\/(.*)/.exec(path)?.[1];
	const answer = await fetch(own ? `/sample/v1/${own}` : `/v1/content/${path}`);
	if (!answer.ok) throw new Error(`${answer.status}`);
	const found = await answer.json();
	return own && !own.endsWith('/versions')
		? {
				...found,
				sources: [{ source: 'modkitsu', id: found.id }],
				authors: [],
				marks: [],
				loaders: [],
				gallery: []
			}
		: found;
}
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- somebody else's answer
const project = (p: any): Project => ({
	...p,
	source: p.sources[0].source,
	kind: p.type,
	updated: p.updated_at,
	html: p.body_md ?? '',
	about: {
		games: p.game_versions ?? [],
		published: p.published_at ?? '',
		license: p.license ?? '',
		license_url: p.license_url ?? '',
		client: p.client_side ?? '',
		server: p.server_side ?? '',
		links: p.links ?? {},
		gallery: p.gallery ?? []
	}
});

/** Asks the pretended API of web/, see vite.config.ts. */
async function ask({ method, path, query, kind, body }: Asked) {
	const answer = await fetch(`/sample/v1/${path}${query && `?${query}`}`, {
		method,
		...(body.length && {
			body: new Uint8Array(body),
			headers: { 'content-type': kind }
		})
	});
	return { status: answer.status, body: await answer.text() };
}
let signedIn = !empty;
/** Whose it is, also before the code was given: Rust knows that by another key. */
const me = async () => ({
	...(await (await fetch('/sample/v1/users/kitsune')).json()),
	rename_after: null
});
const signIn = (as: string) => fetch(`/sample/session?as=${as}`);

async function work(title: string, id: string | null) {
	for (let done = 0; done <= 20; done++) {
		job = {
			title,
			instance: id,
			stage: 'Downloading the game',
			done: done * 31e6,
			total: 620e6
		};
		await wait(300);
	}
	job = null;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- as it comes over the bridge
mockIPC(async (command, args: any) => {
	const one = () => instances.find((i) => i.id === args.id)!;
	switch (command) {
		case 'about':
			return {
				version: '0.0.0',
				os: 'windows',
				site: location.origin,
				settings: {
					theme: 'system',
					tray: true,
					hide_in_game: true,
					renew: !address.has('by-hand'),
					discord: true,
					appear: false,
					notify: true
				},
				discord: true
			};
		case 'newer':
			return address.has('newer') ? { version: '9.9.9', installs: true } : null;
		case 'renew':
			await wait(1500);
			throw 'The pretended launcher cannot be replaced.';
		case 'status':
			return { job, games, crash: null, link: null };
		case 'accounts':
			return players;
		case 'refresh_account':
			return players;
		case 'sign_in':
			await wait(1500);
			return (players = {
				...players,
				active: players.all.length ? 'b' : 'a',
				all: [
					...players.all,
					{
						uuid: players.all.length ? 'b' : 'a',
						name: 'KitsuneFox',
						skin: '',
						slim: false,
						picture: '',
						capes: []
					}
				]
			});
		case 'get_offline_lease_status':
			return lease;
		case 'sync_offline_identity':
			await wait(500);
			return (lease = {
				state: 'valid',
				handle: 'KitsuneFox',
				expires_at: until(24 * 7)
			});
		case 'choose_account':
			return (players = { ...players, active: args.uuid });
		case 'me':
			return signedIn ? me() : null;
		case 'modkitsu_sign_in':
			await wait(1000);
			await signIn('kitsune.mfa');
			signedIn = true;
			return me();
		case 'modkitsu_accounts':
			return signedIn
				? [
						{ ...(await me()), active: true },
						{ id: 'second', username: 'maple', display_name: 'Maple', avatar_url: '', active: false }
					]
				: [];
		case 'friends':
			return [
				{
					user_id: '1',
					name: 'rowan',
					nickname: '',
					last_seen: null,
					state: 'asks',
					online: false,
					playing: '',
					code: '',
					via: 'second'
				},
				{
					user_id: '2',
					name: 'momiji',
					nickname: 'Momi',
					last_seen: null,
					state: 'friend',
					online: true,
					playing: 'Cozy Caves',
					code: 'ABC',
					via: ''
				},
				{
					user_id: '3',
					name: 'tanuki',
					nickname: '',
					last_seen: null,
					state: 'asked',
					online: false,
					playing: '',
					code: '',
					via: ''
				}
			];
		case 'game_friends':
			return [{ uuid: 'g', name: 'Dinnerbone', via: 'KitsuneFox' }];
		case 'my_world':
			return 'SAMPLE42';
		case 'set_settings':
		case 'invite_friend':
		case 'modkitsu_switch':
		case 'befriend':
		case 'unfriend':
			return;
		case 'modkitsu_sign_out':
			signedIn = false;
			await signIn('');
			return;
		case 'save_release':
			await wait(1000);
			return 'C:\\Users\\Kit\\Downloads\\pack.zip';
		case 'ask':
			return ask(args.of);
		case 'console':
			if (!args.server) return;
			args.lines.onmessage([]);
			args.lines.onmessage(['[Server thread/INFO]: Starting', '[Server thread/INFO]: Done (2.1s)!']);
			return new Promise(() => {});
		case 'ask_live':
			return;
		case 'live':
			if (args.on) args.lines.onmessage([]);
			return args.on && new Promise(() => {});
		case 'server_file':
			return new TextEncoder().encode('motd=Hello\n').buffer;
		case 'put_server_file':
			return;
		case 'save_server_file':
			await wait(300);
			return true;
		case 'setup_about':
			return {
				version: '9.9.9',
				folder: 'C:\\Users\\Kit\\AppData\\Local\\ModKitsu Launcher',
				there: address.has('there')
			};
		case 'setup_folder':
			return 'D:\\Games\\ModKitsu Launcher';
		case 'setup_install':
			await wait(2500);
			if (address.has('fails')) throw 'Choose another folder.';
			return;
		case 'setup_open':
			return;
		case 'instances':
			return instances;
		case 'instance':
			return one();
		case 'change':
			return Object.assign(one(), args.options);
		case 'create':
			instances = [instance(args.name, { ...args, installed: false }), ...instances];
			return instances[0];
		case 'install':
			await work(`Installing ${args.id}`, args.id);
			one().installed = true;
			return one();
		case 'play':
			games = [[args.id, 1]];
			return;
		case 'join_server': {
			await wait(500);
			const { items } = await (await fetch(`/sample/v1/play/${args.code}/mods`)).json();
			const page = await (await fetch(`/sample/v1/play/${args.code}`)).json();
			// eslint-disable-next-line @typescript-eslint/no-explicit-any -- somebody else's answer
			const strangers = items.filter((m: any) => !m.source && !args.trusted.includes(m.sha512));
			if (strangers.length) return { instance: null, strangers, by_hand: [] };
			const its = instance(page.title, { server: { id: page.id, code: page.code, address: '' } });
			instances = [its, ...instances];
			games = [[its.id, 1]];
			return { instance: null, strangers: [], by_hand: [] };
		}
		case 'stop_game':
			games = [];
			return;
		case 'switch':
			one().items.find((i) => i.file === args.file)!.on = args.on;
			return { ...one() };
		case 'pin':
			one().items.find((i) => i.file === args.file)!.pinned = args.pinned;
			return { ...one() };
		case 'duplicate':
			instances = [{ ...one(), id: `${args.id} (2)`, name: `${one().name} (2)` }, ...instances];
			return instances[0];
		case 'bring':
			return null;
		case 'shortcut':
			return 'C:/Desktop/sample.url';
		case 'may_play':
			return false;
		case 'restore_points':
			return [Date.now() - 3_600_000, Date.now() - 86_400_000];
		case 'restore':
			return one();
		case 'bisect':
			return null;
		case 'bisect_start':
			return { suspects: ['Sodium.jar', 'my-own-mod.jar'], trying: ['Sodium.jar'], found: null };
		case 'bisect_answer':
			return { suspects: ['Sodium.jar'], trying: [], found: 'Sodium.jar' };
		case 'bisect_stop':
		case 'remove_screenshot':
			return;
		case 'screenshots':
			return [1, 2, 3].map((n) => ({ name: `2026-12-3${n}.png`, taken: Date.now() / 1000 - n * 3600 }));
		case 'screenshot': {
			const canvas = new OffscreenCanvas(320, 180);
			const brush = canvas.getContext('2d')!;
			brush.fillStyle = '#7aa7d9';
			brush.fillRect(0, 0, 320, 180);
			brush.fillStyle = '#5b8c3e';
			brush.fillRect(0, 110, 320, 70);
			return (await canvas.convertToBlob()).arrayBuffer();
		}
		case 'world_code':
			return null;
		case 'world_open':
			return 'Q7MX3KPD';
		case 'world_close':
		case 'world_join':
			return;
		case 'share':
			one().share = { id: 's', code: 'KJ7M2Q9P', revision: 1, mine: true };
			return { ...one() };
		case 'unshare':
			one().share = null;
			return { ...one() };
		case 'my_shared':
			return [{ id: 's', code: 'KJ7M2Q9P', name: 'Skyblock', game: '1.21.4', loader: 'fabric', revision: 2 }];
		case 'shared':
			return {
				entry: { id: 's', code: args.code, name: 'Skyblock', game: '1.21.4', loader: 'fabric', revision: 2 },
				contents: { options: '', items: [{ title: 'Sodium' }, { title: 'Lithium' }], missing: ['own.jar'] },
				mine: false
			};
		case 'adopt':
			return instances[0];
		case 'updates':
			return [
				{
					file: 'Sodium.jar',
					release: { number: '1.3.0', source: 'modrinth', project: 'Sodium' }
				}
			];
		case 'versions_of_game': {
			const all = await (
				await fetch('https://piston-meta.mojang.com/mc/game/version_manifest_v2.json')
			).json();
			return {
				latest: all.latest,
				offline: false,
				versions: all.versions.map((v: Record<string, string>) => ({
					id: v.id,
					kind: v.type,
					released: v.releaseTime
				}))
			};
		}
		case 'builds':
			await wait(400);
			return [
				{ version: '0.21.0-beta', stable: false },
				{ version: '0.20.1', stable: true }
			];
		case 'search': {
			const { words, source, kind, game, loaders, categories, sort, page, after } = args.query;
			const asked = new URLSearchParams({ q: words, sort, page, ...(sort !== 'relevance' && { after }) });
			if (kind) asked.set('type', kind);
			if (source) asked.set('source', source);
			if (game) asked.set('game_version', game);
			for (const loader of loaders) asked.append('loader', loader);
			for (const one of categories) asked.append('category', one);
			const found = await site(`search?${asked}`);
			return { ...found, items: found.items.map(project) };
		}
		case 'project': {
			const p = project(await site(`${args.source}/projects/${args.id}`));
			const { markdown } = await import('#web/lib/server/markdown.ts');
			return { ...p, html: markdown(p.html, (url) => url) };
		}
		case 'brief':
			return project(await site(`${args.source}/projects/${args.id}`));
		case 'tags':
			return (await (await fetch('/v1/tags')).json()).items;
		case 'releases':
			return (await site(`${args.source}/projects/${args.project}/versions`)).items.map(
				(v: Record<string, unknown>) => ({
					source: args.source,
					id: v.id,
					project: v.project_id,
					number: v.version_number,
					channel: v.channel,
					published: v.published_at,
					changelog: v.changelog_md ?? '',
					games: v.game_versions,
					loaders: v.loaders,
					needs: ((v.dependencies ?? []) as Record<string, string>[]).map((d) => ({
						project: d.project_id,
						version: null,
						required: d.kind === 'required',
						incompatible: d.kind === 'incompatible'
					}))
				})
			);
		case 'recognise': {
			const it = one();
			// What came by hand is known by its content, all but one.
			it.items = it.items.map((i) =>
				i.source || /^my-own/.test(i.title)
					? i
					: {
							...i,
							title: i.title.replace(/[-.].*$/, ''),
							number: '0.8.15',
							source: 'modrinth',
							project: i.title
						}
			);
			return it;
		}
		case 'copy_keys':
			return 41;
		case 'worlds':
			return empty ? [] : [{ folder: 'New World', played: Date.now() / 1000 - 90_000 }];
		case 'logs':
			return ['logs/launcher.log', 'logs/latest.log', 'crash-reports/crash-1.txt'];
		case 'log':
			return args.name === 'logs/latest.log'
				? Array.from({ length: 200 }, (_, n) => `[12:00:${n}] [main/INFO]: Line ${n}`).join('\n')
				: `[12:00:01] [main/INFO]: Loading Minecraft 1.21.4 with Fabric Loader 0.20.1
[12:00:02] [main/WARN]: Config of lithium.properties is from another version
${Array.from({ length: 60 }, (_, n) => `[12:00:03] [Render thread/INFO]: Loaded texture ${n}`).join('\n')}
[12:00:04] [main/ERROR]: Incompatible mods found!
net.fabricmc.loader.impl.FormattedException: Some of your mods are incompatible with the game or each other!
	 - Mod 'Iris' (iris) 1.8.8 requires version 0.6.13 of mod 'Sodium' (sodium), which is missing!
	at net.fabricmc.loader.impl.FabricLoaderImpl.load(FabricLoaderImpl.java:195)
	at net.fabricmc.loader.impl.launch.knot.Knot.init(Knot.java:146)
[12:00:05] [main/INFO]: Stopping!`;
		case 'skins':
			return skins;
		case 'skin_picture':
			if (args.url === 'cape') return (await png(foxCape())).arrayBuffer();
			return pictures.get(args.url) ?? (await fetch(args.url)).arrayBuffer();
		case 'add_skin': {
			const id = String(++count);
			pictures.set(id, new Uint8Array(args.png).buffer);
			const made = {
				id,
				name: args.name,
				slim: args.slim,
				edition: args.edition,
				active: false,
				url: id
			};
			skins = [made, ...skins];
			return;
		}
		case 'wear':
			skins = skins.map((s) => ({ ...s, active: s.id === args.id }));
			return;
		case 'wear_in_game':
			return players.all[0];
		case 'cape_in_game':
			for (const cape of players.all[0]!.capes) cape.active = cape.id === args.id;
			return players;
		case 'player_skin':
			await wait(500);
			return { name: args.name, slim: false, url: 'player' };
		case 'save_skin':
			return true;
		case 'delete_skin':
			skins = skins.filter((s) => s.id !== args.id);
			return;
		case 'open_page':
		case 'open_payment':
			console.log('opens', args.url);
			return;
		default:
			throw `The pretended launcher has no ${command}.`;
	}
});
// The mocks do not tell what a file comes with.
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- as it comes over the bridge
const inside = (window as any).__TAURI_INTERNALS__;
const mocked = inside.invoke;
const drop = async (about = '') => {
	await wait(400);
	const said = new URLSearchParams(about);
	const into = instances.find((i) => i.id === said.get('id'))!;
	const name = said.get('name')!;
	if (/world/i.test(name)) return { world: name.replace(/\.zip$/, '') };
	if (/broken/i.test(name)) throw `“${name}” is broken. Download it again.`;
	const kind = name.endsWith('.jar') ? 'mod' : /shader/i.test(name) ? 'shader' : 'resourcepack';
	into.items = [
		...into.items,
		item(kind, name, { file: name, number: '', source: null, project: null, sha512: name })
	];
	return { file: kind };
};
inside.invoke = (command: string, args: BodyInit, options: { headers: { to: string; about: string } }) =>
	command === 'drop_file'
		? drop(options.headers.about)
		: command === 'drop_pack'
			? Promise.resolve((instances = [instance('Dropped pack'), ...instances])[0])
			: command === 'send_file'
				? fetch(`/sample${new URL(options.headers.to).pathname}`, {
						method: 'PUT',
						body: args
					})
				: mocked(command, args, options);
await signIn(address.get('as') ?? (empty ? '' : 'kitsune'));
await import('./main.ts');
