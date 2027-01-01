// What `bun run dev` starts with when there is no .env. All of it is made up.
import { createHash } from 'node:crypto';
import type { components, paths } from '../src/lib/api/schema.d.ts';
import { fee } from '../src/lib/payouts.ts';

import { sampleTags } from './tags.ts';

type Schemas = components['schemas'];
type Items<P extends keyof paths> = paths[P] extends {
	get: { responses: { 200: { content: { 'application/json': { items: (infer T)[] } } } } };
}
	? T
	: never;
type Role = Schemas['member']['role'];
type Visibility = Schemas['collection']['visibility'];

export const hash = (value: string | Uint8Array) => createHash('sha512').update(value).digest('hex');
let made = 0;
/** Ids in the shape of the real ones, the same after every reset. */
export const newId = () => `00000000-0000-7000-8000-${String(++made).padStart(12, '0')}`;

export function sampleData() {
	made = 0;
	const ago = (days: number) => new Date(Date.now() - days * 86_400_000).toISOString();
	const month = (back: number) => {
		const now = new Date();
		return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - back, 1)).toISOString().slice(0, 7);
	};

	const person = (
		username: string,
		display_name: string,
		role: 'user' | 'creator' | 'moderator' | 'admin' = 'creator'
	) => ({
		id: newId(),
		username,
		display_name,
		role,
		/** SHA-512 of the picture; the drawing for one nobody uploaded is made up. */
		avatar: role === 'user' ? '' : hash(`face of ${username}`),
		created_at: ago(400 - username.length * 31),
		// Staff pages need two-factor.
		// The creator can withdraw, the new player is asked for two-factor first.
		mfa: role !== 'user' || username === 'kitsune'
	});
	const kitsune = person('kitsune', 'Kitsune');
	const player = person('player', 'New Player', 'user');
	const momiji = person('momiji', 'Momiji', 'moderator');
	const tanuki = person('tanuki', 'Tanuki', 'admin');
	const maple = person('maple', 'Maple');
	const rowan = person('rowan', 'Rowan');
	const users = [kitsune, player, momiji, tanuki, maple, rowan];

	type Member = { user_id: string; role: Role; share_bps: number; accepted: boolean };
	type Organization = Schemas['organization'] & { members: Schemas['organizationMember'][] };
	type Project = Omit<Schemas['project'], 'approved' | 'member_role' | 'authors' | 'organization'> & {
		members: Member[];
		week: number;
		organization: Organization | null;
	};
	const projects: Project[] = [];
	const versions: Schemas['version'][] = [];

	const project = (
		owner: { id: string },
		slug: string,
		type: Project['type'],
		title: string,
		summary: string,
		more: Partial<Project> = {}
	) => {
		const age = projects.length;
		const made: Project = {
			...{ id: newId(), slug, type, title, summary, license: 'MIT', visibility: 'public' },
			body_md: `${summary}.\n\n## How to use it\n\n1. Download the file for your version of the game.\n2. Put it in the right folder.\n3. Start the game.`,
			icon: hash(slug),
			gallery: [],
			...{ categories: [], featured_categories: [], disclosures: [], organization: null },
			// Falls off from the first to the last, as downloads do; the week follows another order.
			downloads: Math.round(184_000 / (age + 1) ** 1.3) + ((age * 7919) % 613),
			week: (age * 1237) % 4001,
			created_at: ago(90 + age),
			updated_at: ago(age),
			members: [{ user_id: owner.id, role: 'owner', share_bps: 10_000, accepted: true }],
			...more
		};
		projects.push(made);
		return made;
	};
	const version = (
		of: Project,
		version_number: string,
		loaders: string,
		game_versions: string,
		more: Partial<Schemas['version']> = {}
	) => {
		const status = more.status ?? 'published';
		const made: Schemas['version'] = {
			...{ id: newId(), project_id: of.id, version_number, channel: 'release', side: 'both', status },
			changelog_md: '',
			published_at: status === 'published' ? of.updated_at : null,
			game_versions: game_versions.split(' '),
			loaders: loaders.split(' '),
			dependencies: [],
			files: [
				{
					sha512: hash(`${of.slug} ${version_number}`),
					filename: `${of.slug}-${version_number}.${of.type === 'mod' || of.type === 'plugin' ? 'jar' : 'zip'}`,
					size_bytes: 180_000 + 41_357 * versions.length,
					is_primary: true,
					verdict: status === 'draft' ? 'pending' : 'clean'
				}
			],
			...more
		};
		// The API lists the newest first.
		versions.unshift(made);
		return made;
	};

	const dread = project(
		kitsune,
		'deep-dread',
		'mod',
		'Deep Dread',
		'Underground caverns turn pitch black and terrifying, with eerie noises and lurking monsters',
		{
			gallery: [hash('scene 1'), hash('scene 2'), hash('scene 3')],
			body_md: `Caves are too friendly. **Deep Dread** makes the dark below Y=0 worth fearing again, without adding a single new block.

[![Minecraft 26.1](https://img.shields.io/badge/Minecraft-26.1-3aa56b)](https://example.com/deep-dread) ![License MIT](https://img.shields.io/badge/license-MIT-4a7fd0)

![The fox of ModKitsu carries a crate](https://raw.githubusercontent.com/SkyTeamExec/modkitsu/main/brand/social/readme-dark.png)

## What it does

- Light falls off faster underground, and torches flicker.
- Footsteps, dripping water and *something else* echo from tunnels you have not opened.
- Mobs keep their distance until your light runs out.

## Settings

| Setting | Default | What it changes |
| --- | --- | --- |
| \`darkness\` | \`0.7\` | How quickly light fades |
| \`echoes\` | \`true\` | Sounds from unexplored tunnels |

<details>
<summary>dread.toml</summary>

\`\`\`toml
[dread]
darkness = 0.7
echoes = true
\`\`\`

</details>

> Works on servers. Players without the mod can still join.

[Source code](https://example.com/deep-dread)`,
			members: [
				{ user_id: kitsune.id, role: 'owner', share_bps: 7000, accepted: true },
				{ user_id: maple.id, role: 'maintainer', share_bps: 3000, accepted: true },
				{ user_id: rowan.id, role: 'uploader', share_bps: 0, accepted: false }
			]
		}
	);
	const library = project(maple, 'cavern-lib', 'mod', 'Cavern Lib', 'Shared code for mods that change caves');
	const depends = [
		{
			project_id: library.id,
			project_slug: library.slug,
			project_title: library.title,
			kind: 'required' as const
		}
	];
	// Enough of everything for its list to have pages.
	for (let n = 0; n < 45; n++) version(library, `1.${Math.floor(n / 5)}.${n % 5}`, 'fabric', '1.20.1');
	version(library, '2.1.0', 'fabric quilt', '1.21.4 1.21.1');
	version(dread, '0.9.0', 'forge', '1.20.1');
	version(dread, '1.1.0-beta.1', 'fabric', '1.21.11', { channel: 'beta' });
	version(dread, '1.0.0', 'fabric quilt', '1.21.4 1.21.1', {
		changelog_md: '- Torches flicker less in rain\n- Fixed echoes on servers',
		dependencies: depends
	});
	const waiting = version(dread, '1.2.0', 'fabric', '1.21.11', {
		status: 'in_review',
		changelog_md: 'Echoes now follow the shape of the cave.',
		dependencies: depends
	});
	const rejected = version(dread, '1.1.0', 'fabric', '1.21.10', { status: 'rejected' });
	version(dread, '1.3.0', 'fabric', '26.1', { status: 'draft', files: [] });

	for (const line of `harvest-helper|mod|Harvest Helper|Replants wheat and carrots for you after picking them|fabric|1.21.4 1.21.1 1.20.1
chest-sorter|mod|Chest Sorter|Tidies your storage boxes with one click|neoforge|1.21.1
lantern-trails|mod|Lantern Trails|Leaves a faint path of light where you have walked|fabric|1.21.11 1.21.10
slow-rivers|mod|Slow Rivers|Boats drift with the current and water sounds change with depth|quilt|1.20.1
copper-post|mod|Copper Post|Send items between villages through copper pipes|forge|1.20.1 1.19.2
quiet-nights|plugin|Quiet Nights|One sleeping player is enough to skip the night on a server|paper|1.21.4
claim-stakes|plugin|Claim Stakes|Protect a base by placing four fence posts around it|spigot|1.21.4 1.20.6
town-ledger|plugin|Town Ledger|Shared bank books for towns, written on real lecterns|paper|1.21.1
door-bells|plugin|Door Bells|Ring before you enter a claimed house|paper|1.20.4
first-winter|modpack|First Winter|A survival pack about one long cold season|fabric|1.20.1
rail-and-ruin|modpack|Rail and Ruin|Rebuild an old railway across a ruined map|neoforge|1.21.1
small-steps|modpack|Small Steps|A light pack for old laptops and new players|fabric|1.21.4
plain-paper|resourcepack|Plain Paper|Flat colours and thin outlines at 16 by 16|vanilla|1.21.4 1.21.1
mossy-stone|resourcepack|Mossy Stone|Older, greener stone textures for overgrown builds|vanilla|1.21.4
clear-ores|resourcepack|Clear Ores|Ore textures that colour-blind players can tell apart|vanilla|1.21.11 1.21.4
three-hearts|datapack|Three Hearts|Everyone starts with three hearts and earns the rest|vanilla|1.21.4
fair-trades|datapack|Fair Trades|Villager prices follow what the village lacks|vanilla|1.21.1
night-market|datapack|Night Market|A trader camp appears on every full moon|vanilla|1.21.4
soft-dusk|shader|Soft Dusk|Long shadows and warm light when the day ends|iris optifine|1.21.4 1.21.1
paper-moon|shader|Paper Moon|A drawn look with thick outlines that old laptops can run|iris|1.21.4
clear-lakes|shader|Clear Lakes|Water that mirrors the sky, and light that bends below it|iris canvas|1.21.11 1.21.4
kite-season|mod|Kite Season|Fly kites that show the direction of the weather|fabric|1.21.4
map-pins|mod|Map Pins|Write short notes on maps and share them|neoforge|1.21.4`.split('\n')) {
		const [slug, type, title, summary, loader, games] = line.split('|') as [
			string,
			Project['type'],
			...string[]
		];
		version(project(maple, slug, type, title!, summary!), '1.0.0', loader!, games!);
	}
	// Enough of them for lists with several pages.
	const [looks, things] = [
		'Amber Birch Cobalt Drifting Ember Frosted Gilded Hollow'.split(' '),
		'Anvils Bridges Cellars Docks Elevators Furnaces'.split(' ')
	];
	const kinds = [
		['mod', 'fabric'],
		['plugin', 'paper'],
		['modpack', 'neoforge'],
		['resourcepack', 'vanilla'],
		['datapack', 'vanilla']
	] as const;
	for (const [n, thing] of things.entries())
		for (const [m, look] of looks.entries()) {
			const [type, loader] = kinds[(n + m) % kinds.length]!;
			const title = `${look} ${thing}`;
			version(
				project(
					[maple, rowan, kitsune][(n * m) % 3]!,
					title.toLowerCase().replace(' ', '-'),
					type,
					title,
					`${title} for builders who want ${thing.toLowerCase()} that look lived in`
				),
				'1.0.0',
				loader,
				m % 2 ? '1.21.4' : '1.21.1 1.20.1'
			);
		}
	const of = (slug: string) => projects.find((p) => p.slug === slug)!;
	of('lantern-trails').members = [
		{ user_id: maple.id, role: 'owner', share_bps: 10_000, accepted: true },
		{ user_id: kitsune.id, role: 'uploader', share_bps: 0, accepted: false }
	];
	project(kitsune, 'still-secret', 'plugin', 'Still Secret', 'Nobody outside the team sees this yet', {
		visibility: 'draft',
		icon: '',
		downloads: 0,
		week: 0
	});
	const hidden = project(kitsune, 'borrowed-name', 'mod', 'Borrowed Name', 'Hidden after a report', {
		visibility: 'hidden'
	});
	version(hidden, '1.0.0', 'fabric', '1.21.4');
	const strange = version(of('door-bells'), '1.1.0', 'paper', '1.21.4', { status: 'in_review' });
	strange.files[0]!.verdict = 'suspicious';

	const waits = project(rowan, 'ember-lamps', 'mod', 'Ember Lamps', 'Lamps that glow brighter near lava', {
		...{ visibility: 'draft', downloads: 0, week: 0, categories: ['building'] }
	});
	const earlier = version(waits, '0.9.0', 'fabric', '1.21.1', { status: 'in_review' });
	const tested = version(waits, '1.0.0', 'fabric quilt', '1.21.4', {
		...{ status: 'in_review', changelog_md: 'The first version for everybody.', dependencies: depends }
	});

	const reviewFiles = (v: Schemas['version']) =>
		v.files.map(({ sha512, filename, size_bytes, is_primary }) => ({
			sha512,
			filename,
			size_bytes,
			is_primary
		}));
	const review = (of: Project, v: Schemas['version'] | null, more: Partial<Schemas['reviewItem']>) => ({
		...{ id: newId(), kind: 'version' as const, project_id: of.id, version_id: v?.id ?? null },
		...{ submitted_by: of.members[0]!.user_id, files: v ? reviewFiles(v) : [], created_at: ago(2) },
		...{ status: 'open' as const, outcome: null, findings: {}, others: [], report: null },
		diff: v && { added: reviewFiles(v), removed: [] },
		...more
	});
	const items: Schemas['reviewItem'][] = [
		review(waits, tested, {
			...{ kind: 'project', diff: null },
			others: [{ version_id: earlier.id, files: reviewFiles(earlier), findings: {} }]
		}),
		review(dread, waiting, {
			findings: {
				[waiting.files[0]!.sha512]: [
					{ engine: 'classfile', rule: 'native_code', severity: 'suspicious', detail: 'brings native code' }
				]
			}
		}),
		review(of('door-bells'), strange, {
			findings: {
				[strange.files[0]!.sha512]: [
					{ engine: 'yara', rule: 'runtime_exec', severity: 'suspicious', detail: 'starts another program' },
					{
						engine: 'classfile',
						rule: 'url_class_loader',
						severity: 'suspicious',
						detail: 'loads code from the network'
					}
				]
			}
		}),
		review(of('kite-season'), null, {
			kind: 'report',
			submitted_by: rowan.id,
			report: 'The kite texture is taken from my resource pack.'
		})
	];
	const reports: Schemas['report'][] = [
		{
			...{ id: newId(), reporter_id: rowan.id, project_id: of('kite-season').id, version_id: null },
			...{ reason: items[3]!.report!, item_id: items[3]!.id, status: 'open', created_at: ago(1) }
		},
		{
			...{ id: newId(), reporter_id: player.id, project_id: hidden.id, version_id: null },
			...{
				reason: 'It uses the name of another mod.',
				item_id: newId(),
				status: 'closed',
				created_at: ago(6)
			}
		}
	];
	type Decision = Schemas['decision'] & { project_id: string };
	const decision = (of: Project, v: Schemas['version'] | null, more: Partial<Decision>): Decision => ({
		...{
			id: newId(),
			project_id: of.id,
			version_id: v?.id ?? null,
			decision: 'rejected' as const,
			reason: ''
		},
		...{ created_at: ago(4), appeal: null, appeal_reason: null, ...more }
	});
	const decisions = [
		decision(dread, rejected, { reason: 'The archive holds a second mod that the page does not mention.' }),
		decision(hidden, null, { decision: 'hidden', reason: 'The name belongs to another mod.', appeal: 'open' })
	];
	// One more of each kind, so that the appeals look like the list they are.
	const more = (of: Project, v: Schemas['version'] | null, why: string, answer: string) => {
		const what = v ? ('rejected' as const) : ('hidden' as const);
		const made = decision(of, v, { decision: what, reason: why, appeal: 'open' });
		decisions.push(made);
		return {
			...{ id: newId(), decision_id: made.id, user_id: rowan.id, project_id: of.id },
			...{ version_id: made.version_id, decision: what, decision_reason: why },
			...{ reason: answer, created_at: ago(1) }
		};
	};
	const appeals: Schemas['appeal'][] = [
		more(
			waits,
			earlier,
			'The file does not start with the versions it names.',
			'It starts on 1.21.1 here. The log is on the page now.'
		),
		more(
			of('door-bells'),
			null,
			'The description does not say what the plugin does.',
			'I wrote it out, with pictures of each bell.'
		),
		{
			...{
				id: newId(),
				decision_id: decisions[1]!.id,
				user_id: kitsune.id,
				project_id: hidden.id,
				version_id: null
			},
			...{
				reason: 'I asked its author, who agreed.',
				decision: 'hidden',
				decision_reason: decisions[1]!.reason
			},
			created_at: ago(2)
		}
	];

	const comment = (
		of: Project,
		author: ReturnType<typeof person>,
		body_md: string,
		days: number
	): Schemas['comment'] => ({
		...{ id: newId(), project_id: of.id, author_id: author.id, author_name: author.display_name },
		...{ body_md, created_at: ago(days) }
	});
	const notice = (
		to: typeof kitsune,
		kind: Items<'/v1/me/notifications'>['kind'],
		message: string,
		link: string,
		days: number
	) => ({ ...{ user_id: to.id, id: newId(), kind, message, link }, created_at: ago(days), read: days > 3 });

	const settlement = (back: number, net_micros: number): Schemas['settlement'] => ({
		...{ period: month(back), net_micros, creator_bps: 8000, transaction_id: newId(), reversal_id: null },
		created_at: ago(30 * back - 25)
	});
	const settlements = [
		settlement(1, 184_250_000),
		settlement(2, 96_500_000),
		...Array.from({ length: 28 }, (_, n) => settlement(n + 3, 90_000_000 - n * 2_500_000))
	];
	const unpaid = { payout_id: null, method: null, status: null } as const;
	const ledger: (Items<'/v1/me/revenue'> & { user_id: string })[] = settlements.map((s) => ({
		...{ ...unpaid, destination_hint: null, fee_micros: null, note: null },
		...{
			user_id: kitsune.id,
			id: newId(),
			transaction_id: s.transaction_id,
			kind: 'ad_revenue',
			period: s.period
		},
		...{ amount_micros: s.net_micros / 5, currency: 'USD', created_at: s.created_at }
	}));
	const method = (id: Schemas['payoutMethodID'], fee_bps: number, min_fee_micros: number) => ({
		...{ id, enabled: true, fee_bps, min_fee_micros, minimum_micros: 1_000_000 }
	});
	const methods = [
		...[method('paypal', 384, 250_000), method('usdc', 100, 0)],
		...[method('gift_card', 0, 0), method('charity', 0, 0)]
	];
	const payouts: (Schemas['payout'] & { user_id: string; destination: string | null })[] = [];
	const withdrawal = (to: string | null, amount_micros: number, days: number) => {
		const id = newId();
		const status = to ? ('requested' as const) : ('paid' as const);
		const about = { method: 'paypal', status, destination_hint: 'k…@example.test' } as const;
		const booked = { note: to ? '' : 'Sample payment 1042', created_at: ago(days) };
		const fee_micros = fee(methods[0]!, amount_micros);
		payouts.push({
			...{ ...about, ...booked, id, user_id: kitsune.id, amount_micros, fee_micros, country: '' },
			...{ destination: to, decided_at: to ? null : ago(days - 1) }
		});
		ledger.push({
			...{ ...about, ...booked, id: newId(), user_id: kitsune.id, transaction_id: newId(), payout_id: id },
			...{ kind: 'payout', period: '', amount_micros: -amount_micros, currency: 'USD', fee_micros }
		});
	};
	withdrawal('kitsune@example.test', 25_000_000, 1);
	withdrawal(null, 60_000_000, 40);
	ledger.sort((a, b) => b.created_at.localeCompare(a.created_at));

	const tagged: Record<string, string> = {
		'deep-dread': 'adventure mobs cursed',
		'cavern-lib': 'library',
		'harvest-helper': 'utility food',
		'chest-sorter': 'storage utility',
		'lantern-trails': 'building utility',
		'slow-rivers': 'transportation world-generation',
		'copper-post': 'technology transportation',
		'quiet-nights': 'management game-mechanics',
		'claim-stakes': 'management social',
		'town-ledger': 'economy social',
		'first-winter': 'adventure challenging',
		'small-steps': 'lightweight optimization',
		'rail-and-ruin': 'quests technology',
		'plain-paper': 'simple interface items 16x',
		'mossy-stone': 'themed blocks 32x',
		'clear-ores': 'tweaks blocks 16x',
		'soft-dusk': 'realistic shadows atmosphere high-impact',
		'paper-moon': 'cartoon potato',
		'clear-lakes': 'semi-realistic reflections foliage medium-impact',
		'three-hearts': 'game-mechanics',
		'fair-trades': 'economy',
		'night-market': 'economy adventure'
	};
	for (const [slug, categories] of Object.entries(tagged)) of(slug).categories = categories.split(' ');
	dread.featured_categories = ['adventure', 'mobs'];
	dread.disclosures = [
		{ id: 'intense', note: 'Sudden noises and flickering light, both can be turned down.' }
	];
	of('town-ledger').disclosures = [{ id: 'data-collection', note: '' }];

	const organization = (
		slug: string,
		name: string,
		summary: string,
		members: [who: { id: string }, role: Role, accepted?: boolean][]
	): Organization => ({
		...{ id: newId(), slug, name, summary, icon: hash(slug), created_at: ago(200) },
		members: members.map(([{ id }, role, accepted = true]) => ({ user_id: id, role, accepted }))
	});
	const organizations = [
		organization('cave-club', 'Cave Club', 'We make the underground worth a second look.', [
			[kitsune, 'owner'],
			[maple, 'maintainer'],
			[rowan, 'uploader', false]
		]),
		organization('maple-works', 'Maple Works', 'Small helpers for farms and towns.', [
			[maple, 'owner'],
			[kitsune, 'uploader', false]
		])
	];
	dread.organization = library.organization = organizations[0]!;
	of('harvest-helper').organization = organizations[1]!;

	const linked = new Map<string, Set<Schemas['provider']>>();

	const news: components['schemas']['NewsPost'][] = [
		['new-look', 'A new look, and a fox', 'ModKitsu has a new design, in light and dark.'],
		['one-account', 'One account, several ways to sign in', 'Link several providers to the same account.']
	].map(([slug, title, summary]) => ({
		...{ id: newId(), slug: slug!, title: title!, summary: summary!, date: '2026-12-26' },
		...{ body: '# Sample\n\nA sample post of `bun run dev`.', banner: `/news/${slug}.png` }
	}));

	return {
		news,
		tags: sampleTags(),
		season: {
			...{ chosen: 'none', scheduled: false },
			periods: [
				{ season: 'snow', starts: '12-01', ends: '02-29' },
				{ season: 'lunar', starts: '02-06', ends: '02-20' },
				{ season: 'halloween', starts: '10-18', ends: '10-31' },
				{ season: 'newyear', starts: '12-27', ends: '01-02' },
				{ season: 'ramadan', starts: '02-08', ends: '03-12' },
				{ season: 'earth', starts: '04-20', ends: '04-22' },
				{ season: 'minecraft', starts: '05-15', ends: '05-19' },
				{ season: 'anniversary', starts: '12-25', ends: '12-26' },
				{ season: 'spring', starts: '03-01', ends: '05-31' },
				{ season: 'summer', starts: '06-01', ends: '08-31' },
				{ season: 'autumn', starts: '09-01', ends: '11-30' }
			]
		} as Omit<Schemas['season'], 'season'>,
		organizations,
		...{ users, projects, versions, items, reports, decisions, appeals, settlements, ledger },
		...{ methods, payouts },
		comments: [
			comment(dread, rowan, 'The echoes got me. I sealed the tunnel and moved house.', 1),
			comment(dread, maple, 'Runs fine next to **Lantern Trails**.', 5),
			...Array.from({ length: 48 }, (_, n) =>
				comment(dread, n % 3 ? rowan : maple, `Sample comment ${n + 1}.`, 6 + n)
			)
		],
		/** "user project" */
		follows: new Set([`${kitsune.id} ${of('lantern-trails').id}`, `${player.id} ${dread.id}`]),
		logs: [] as {
			id: string;
			owner_id: string;
			title: string;
			text: string;
			created_at: string;
			expires_at: string;
		}[],
		collections: [
			{
				...{ id: newId(), owner_id: kitsune.id, name: 'Cosy winter evenings' },
				description: 'Small things that make a base feel like home, for when it snows outside.',
				...{ visibility: 'public' as Visibility, created_at: ago(40), updated_at: ago(2) },
				inside: [of('lantern-trails').id, library.id, of('harvest-helper').id]
			},
			{
				...{ id: newId(), owner_id: kitsune.id, name: 'To try next', description: '' },
				...{ visibility: 'private' as Visibility, created_at: ago(9), updated_at: ago(5) },
				inside: [dread.id]
			}
		],
		notifications: [
			notice(kitsune, 'comment', 'Rowan commented on Deep Dread', '/projects/deep-dread/comments', 1),
			notice(kitsune, 'new_version', 'Lantern Trails 1.0.0 is out', '/projects/lantern-trails/versions', 2),
			notice(
				kitsune,
				'decision',
				'Deep Dread 1.1.0 was rejected',
				`/dashboard/deep-dread/versions/${rejected.id}`,
				4
			),
			...Array.from({ length: 48 }, (_, n) =>
				notice(kitsune, 'comment', `Sample notification ${n + 1}`, '/projects/deep-dread/comments', 5 + n)
			),
			notice(tanuki, 'security', 'Two-factor authentication was turned on', '/settings/security', 2)
		],
		preferences: new Map<string, Schemas['preference'][]>(),
		/** The providers an account can be signed in to with; everybody begins with one. */
		accounts: (user: string) => {
			if (!linked.has(user)) linked.set(user, new Set(['github']));
			return linked.get(user)!;
		},
		tokens: [
			{
				...{
					user_id: kitsune.id,
					id: newId(),
					name: 'Gradle on the build server',
					scopes: ['version:write']
				},
				...{ created_at: ago(20), expires_at: ago(-70), last_used_at: ago(1) }
			}
		],
		sessions: (
			[
				['1', 'Firefox on Windows', 0, 2],
				['2', 'Safari on iPhone', 1, 12],
				['3', '', 9, 26]
			] as const
		).map(([n, device, used, made]) => ({
			...{ id: `00000000-0000-7000-9000-00000000000${n}`, device, current: n === '1' },
			...{ created_at: ago(made), last_used_at: ago(used), expires_at: ago(made - 30) }
		})),
		rates: [
			{ period: month(3), creator_bps: 8000 },
			{ period: month(-1), creator_bps: 8250 }
		],
		uploads: new Map<
			string,
			{
				target: string;
				kind: 'file' | 'icon' | 'gallery' | 'organization';
				filename: string;
				primary: boolean;
				data?: Uint8Array;
			}
		>(),
		/** Bytes people uploaded, by SHA-512. */
		skins: [] as {
			user_id: string;
			id: string;
			name: string;
			slim: boolean;
			edition?: 'java' | 'bedrock';
			cape: boolean;
			active: boolean;
			created_at: string;
		}[],
		blobs: new Map<string, Uint8Array>()
	};
}
export type Data = ReturnType<typeof sampleData>;
