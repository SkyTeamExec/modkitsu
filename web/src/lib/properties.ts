// The settings of a Minecraft server, as its server.properties has them.

/** Those ModKitsu sets itself: the port it recorded, and no way in that nobody watches. */
const MANAGED =
	/^(server-(port|ip)|enable-rcon|rcon\..*|query\.port|broadcast-rcon-to-ops|management-server-.*|status-heartbeat-interval)$/;
export const managed = (key: string) => MANAGED.test(key);

type Kind =
	| { yes: true }
	| { min?: number; max?: number; unit?: string }
	| { options: [value: string, text: string][] }
	| { text: number };
export type Setting = { key: string; label: string; hint?: string; at: string } & Kind;
const on = (key: string, at: string, label: string, hint?: string): Setting => ({
	...{ key, at, label, hint },
	yes: true
});
const number = (
	key: string,
	at: string,
	label: string,
	hint: string,
	range: { min?: number; max?: number; unit?: string }
): Setting => ({ key, at, label, hint, ...range });
const text = (key: string, at: string, label: string, hint?: string): Setting => ({
	...{ key, at, label, hint },
	text: 500
});
const pick = (
	key: string,
	at: string,
	label: string,
	hint: string,
	options: [string, string][]
): Setting => ({
	...{ key, at, label, hint, options }
});

const NEW_WORLD = 'Counts when a world is made, not for the one there is.';
/** Those people know by another name than the game does. What is not here is shown by its key. */
export const SETTINGS: Setting[] = [
	text('motd', 'Players', 'Message of the day', 'What players see below the name in their server list.'),
	number('max-players', 'Players', 'Most players at once', '', { min: 1, max: 1000, unit: 'players' }),
	on('white-list', 'Players', 'Whitelist', 'Only players on the whitelist can join.'),
	on(
		'enforce-whitelist',
		'Players',
		'Send away who leaves the whitelist',
		'Players who are taken off it are disconnected at once.'
	),
	on(
		'online-mode',
		'Players',
		'Check accounts with Mojang',
		'Off: anyone can play under any name, and players with a ModKitsu name can join.'
	),
	on(
		'enforce-secure-profile',
		'Players',
		'Signed chat only',
		'Only players whose chat is signed by Mojang can join.'
	),
	on(
		'prevent-proxy-connections',
		'Players',
		'Refuse VPNs and proxies',
		'Refuses players whose network differs from the one they signed in with.'
	),
	number('player-idle-timeout', 'Players', 'Disconnect idle players after', '0 never does.', {
		...{ min: 0, unit: 'minutes' }
	}),
	on('hide-online-players', 'Players', 'Hide who is online', 'The server list does not show names.'),
	on('enable-status', 'Players', 'Show as online', 'Off: it looks offline in the server list.'),
	on('accepts-transfers', 'Players', 'Accept players sent by other servers'),

	pick('gamemode', 'Rules', 'Game mode', 'For players who are new here.', [
		['survival', 'Survival'],
		['creative', 'Creative'],
		['adventure', 'Adventure'],
		['spectator', 'Spectator']
	]),
	on('force-gamemode', 'Rules', 'Always start in this game mode', 'Players get it each time they join.'),
	pick('difficulty', 'Rules', 'Difficulty', 'How hard mobs hit, and what hunger does.', [
		['peaceful', 'Peaceful'],
		['easy', 'Easy'],
		['normal', 'Normal'],
		['hard', 'Hard']
	]),
	on('hardcore', 'Rules', 'Hardcore', 'Players who die can only watch.'),
	on('pvp', 'Rules', 'Players can hurt each other'),
	on('allow-flight', 'Rules', 'Allow flying', 'Off: players who fly with a mod are disconnected.'),
	on('enable-command-block', 'Rules', 'Command blocks'),
	number(
		'spawn-protection',
		'Rules',
		'Protected blocks around the spawn',
		'Only operators can build there. 0 is none.',
		{
			...{ min: 0, unit: 'blocks' }
		}
	),
	pick('op-permission-level', 'Rules', 'What operators may do', '', [
		['0', 'Nothing more'],
		['1', 'Build in the protected spawn'],
		['2', 'Use cheats and command blocks'],
		['3', 'Manage players'],
		['4', 'Everything, also stop the server']
	]),

	text('level-name', 'World', 'World folder', 'Another name opens another world, or makes a new one.'),
	text('level-seed', 'World', 'Seed', `${NEW_WORLD} Empty is random.`),
	pick('level-type', 'World', 'World type', NEW_WORLD, [
		['minecraft:normal', 'Normal'],
		['minecraft:flat', 'Flat'],
		['minecraft:large_biomes', 'Large biomes'],
		['minecraft:amplified', 'Amplified'],
		['minecraft:single_biome_surface', 'One biome']
	]),
	on('generate-structures', 'World', 'Villages and other structures', NEW_WORLD),
	on('allow-nether', 'World', 'The Nether'),
	on('spawn-monsters', 'World', 'Monsters'),
	on('spawn-animals', 'World', 'Animals'),
	on('spawn-npcs', 'World', 'Villagers'),
	number('max-world-size', 'World', 'Farthest edge of the world', 'Counted from the middle.', {
		...{ min: 1, max: 29_999_984, unit: 'blocks' }
	}),

	number('view-distance', 'Performance', 'View distance', 'How far players see. Lower needs less memory.', {
		...{ min: 3, max: 32, unit: 'chunks' }
	}),
	number(
		'simulation-distance',
		'Performance',
		'Simulation distance',
		'How far from players things move and grow. Lower needs less processor.',
		{ min: 3, max: 32, unit: 'chunks' }
	),
	number('entity-broadcast-range-percentage', 'Performance', 'How far mobs and items are seen', '', {
		...{ min: 10, max: 1000, unit: '%' }
	}),
	number('pause-when-empty-seconds', 'Performance', 'Pause when nobody is there, after', '-1 never pauses.', {
		...{ min: -1, unit: 'seconds' }
	}),
	number('max-tick-time', 'Performance', 'Stop when it hangs for', '-1 never stops it.', {
		...{ min: -1, unit: 'ms' }
	}),
	number('network-compression-threshold', 'Performance', 'Compress packets from', '-1 compresses none.', {
		...{ min: -1, unit: 'bytes' }
	}),
	on('sync-chunk-writes', 'Performance', 'Write chunks safely', 'Slower, and a crash damages no world.'),

	text('resource-pack', 'Resource pack', 'Download link', 'A direct link to a .zip file.'),
	text(
		'resource-pack-sha1',
		'Resource pack',
		'SHA-1 of the file',
		'Players download it again when this changes.'
	),
	text('resource-pack-prompt', 'Resource pack', 'Message to players'),
	on('require-resource-pack', 'Resource pack', 'Required', 'Players who refuse the pack are disconnected.')
];

/** What the file says, without its escapes. */
export function parse(file: string): Record<string, string> {
	const found: Record<string, string> = {};
	for (const line of file.split(/\r?\n/)) {
		const [, key, value] = /^\s*([^#!\s=:][^=:\s]*)\s*[=:]?\s*(.*)$/.exec(line) ?? [];
		if (key) found[key] = unescape(value!);
	}
	return found;
}
export const unescape = (value: string) =>
	value.replace(/\\(?:u([\da-f]{4})|(.))/gi, (_, code, char) =>
		code ? String.fromCharCode(parseInt(code, 16)) : char === 'n' ? '\n' : char
	);
/**
 * As the file wants it. Older versions of the game do not read UTF-8 there. Codes for colours that
 * were pasted as \u00a7 are what they stand for already.
 */
export const escape = (value: string) =>
	value
		.replace(/\\(?!u[\da-f]{4})/gi, '\\\\')
		.replaceAll('\n', '\\n')
		.replace(/[^\x20-\x7e]/g, (char) => `\\u${char.charCodeAt(0).toString(16).padStart(4, '0')}`);

/** The settings to show for a file. One the game has not filled in yet gets the most used. */
export function settingsOf(values: Record<string, string>): Setting[] {
	const complete = Object.keys(values).filter((key) => !managed(key)).length > 15;
	const usual = ['motd', 'max-players', 'white-list', 'online-mode', 'gamemode', 'difficulty', 'hardcore'];
	const known = SETTINGS.filter((s) => s.key in values || (!complete && usual.includes(s.key)));
	const others = Object.keys(values)
		.filter((key) => !managed(key) && !SETTINGS.some((s) => s.key === key))
		.sort()
		.map((key): Setting =>
			/^(true|false)$/.test(values[key]!)
				? on(key, 'Everything else', key)
				: text(key, 'Everything else', key)
		);
	return [...known, ...others];
}

/** What the game does when the file does not say. */
export const DEFAULTS: Record<string, string> = {
	...{ motd: 'A Minecraft Server', 'max-players': '20', 'white-list': 'false', 'online-mode': 'true' },
	...{ gamemode: 'survival', difficulty: 'easy', hardcore: 'false' }
};
