import { expect, test } from 'bun:test';
import { escape, managed, parse, settingsOf, unescape } from './properties.ts';

test('server.properties is read as the game writes it', () => {
	const read = parse(
		'#Minecraft server properties\r\n#Mon\r\nlevel-type=minecraft\\:normal\nmotd=\\u00a7aHi \\\\ you\nlevel-seed=\nserver-port=25565\n'
	);
	expect(read).toEqual({
		'level-type': 'minecraft:normal',
		motd: '§aHi \\ you',
		'level-seed': '',
		'server-port': '25565'
	});
});

test('what is written is read back the same', () => {
	for (const value of ['§aHalo é 🦊', 'C:\\worlds', 'two\nlines', 'a=b:c#d']) {
		expect(escape(value)).toMatch(/^[\x20-\x7e]*$/);
		expect(unescape(escape(value))).toBe(value);
	}
	expect(escape('\\u00a7cRed')).toBe('\\u00a7cRed');
});

test('only settings this version has are shown, and none that ModKitsu sets', () => {
	const full = Object.fromEntries(Array.from({ length: 20 }, (_, i) => [`some-${i}`, 'x']));
	const shown = settingsOf({ ...full, pvp: 'true', 'rcon.port': '1', 'new-thing': 'true' });
	expect(shown.map((s) => s.key)).toContain('pvp');
	expect(shown.map((s) => s.key)).not.toContain('difficulty');
	expect(shown.find((s) => s.key === 'new-thing')).toMatchObject({ at: 'Everything else', yes: true });
	expect(shown.some((s) => managed(s.key))).toBe(false);
	// Before the first start the file is nearly empty.
	expect(settingsOf({}).map((s) => s.key)).toContain('difficulty');
});
