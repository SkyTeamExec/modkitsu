import { expect, test } from 'bun:test';
import type { Instance, Item, Project } from './api.ts';
import { aboutLease, duration, filters, fits, inside, join, left, linked, speed, there } from './words.ts';

test('time in words', () => {
	expect(duration(20)).toBe('less than a minute');
	expect(duration(3600)).toBe('1 h');
	expect(duration(12_060)).toBe('3 h 21 min');
	expect(left(100, 0)).toBe('');
	expect(left(1000, 100)).toBe('about 10 s left');
	expect(left(61_000, 1000)).toBe('about 2 min left');
});

test('what can join a server', () => {
	const one = (id: string, game: string, loader: string, played: number | null) =>
		({ id, game, loader, played }) as Instance;
	const all = [
		one('old', '1.21.4', 'vanilla', 1),
		one('modded', '1.21.4', 'fabric', 2),
		one('never', '1.21.4', 'fabric', null),
		one('other', '1.20.1', 'fabric', 9)
	];
	const ids = (loader: string) => fits(all, { loader, game_version: '1.21.4' }).map((i) => i.id);
	expect(ids('paper')).toEqual(['modded', 'old', 'never']);
	expect(ids('vanilla')).toEqual(['modded', 'old', 'never']);
	expect(ids('fabric')).toEqual(['modded', 'never']);
	expect(ids('forge')).toEqual([]);
});

test('a speed needs a while to be known', () => {
	expect(speed([])).toBe(0);
	expect(
		speed([
			{ at: 0, done: 0 },
			{ at: 500, done: 9 }
		])
	).toBe(0);
	expect(
		speed([
			{ at: 0, done: 0 },
			{ at: 2000, done: 4000 }
		])
	).toBe(2000);
	// The next part of a job begins at nothing again.
	expect(
		speed([
			{ at: 0, done: 900 },
			{ at: 2000, done: 0 }
		])
	).toBe(0);
});

test('only links to a project mean something', () => {
	expect(linked('modkitsu://project/fox-tails')).toBe('fox-tails');
	expect(linked('modkitsu://project/fox/')).toBe('fox');
	for (const bad of [
		'modkitsu://install/fox',
		'modkitsu://project/../x',
		'modkitsu://project/a%2Fb',
		'modkitsu://project/a?b',
		'https://project/fox'
	])
		expect(linked(bad)).toBeUndefined();
});

test('addresses on ModKitsu open in the launcher where it has a page of its own for them', () => {
	const at = (path: string) => inside(new URL(path, 'https://modkitsu.com'));
	expect(at('/projects/sodium?loader=fabric')).toEqual({
		page: 'project',
		source: 'modkitsu',
		id: 'sodium'
	});
	expect(at('/search?type=plugin')).toEqual({ page: 'discover', kind: 'plugin' });
	expect(at('/search?type=toString')).toEqual({ page: 'discover', kind: null });
	expect(at('/settings/skins')).toEqual({ page: 'skins' });
	// From the quick search: what was typed, and projects of the other sites.
	expect(at('/search?q=fabric%20api')).toEqual({ page: 'discover', kind: null, words: 'fabric api' });
	expect(at('/projects/modrinth:AANobbMI')).toEqual({ page: 'project', source: 'modrinth', id: 'AANobbMI' });
	for (const other of ['/projects/sodium/versions', '/projects/', '/projects/a%2Fb', '/users/kit', '/help'])
		expect(at(other)).toBeUndefined();
});

test('a project of several sites is shown once', () => {
	const card = (source: 'modrinth' | 'curseforge', id: string, ...marks: string[]) =>
		({
			source,
			id,
			title: id,
			marks,
			sources: [{ source, id }]
		}) as unknown as Project;
	const shown = join([], [card('modrinth', 'm1', 'sodium/ann'), card('modrinth', 'm2', 'chalk/bob')]);
	const all = join(shown, [
		card('curseforge', '1', 'sodium/ann', 'sodium/cid'),
		// Another project of that site, for another loader.
		card('curseforge', '2', 'sodium/ann'),
		card('curseforge', '3', 'chalk/eve'),
		card('modrinth', 'm2', 'chalk/bob')
	]);
	expect(all.map((p) => p.sources.map((s) => s.id).join())).toEqual(['m1,1', 'm2', '2', '3']);
	// Its downloads are the most that one of its sites counts, whichever came first.
	const counted = (source: 'modrinth' | 'curseforge', downloads: number) => ({
		...card(source, source, 'sodium/ann'),
		downloads
	});
	const [few, many] = [counted('modrinth', 5), counted('curseforge', 9)];
	expect(join([few], [many])[0]!.downloads).toBe(9);
	expect(join([many], [few])[0]!.downloads).toBe(9);

	const item = (project: string, ...marks: string[]) => ({ project, marks }) as unknown as Item;
	expect(there([item('1')], all[0]!)).toBeDefined();
	expect(there([item('other', 'sodium/cid')], all[0]!)).toBeDefined();
	expect(there([item('other', 'chalk/bob')], all[0]!)).toBeUndefined();
});

test('categories stand under their headings, only for their kind', () => {
	const tag = (id: string, heading: string, types: string[], kind = 'category') => ({
		...{ kind, id, name: id, icon: '', heading, types }
	});
	const all = [
		tag('magic', '', ['mod', 'modpack']),
		tag('fonts', 'Feature', ['resourcepack']),
		tag('food', '', ['mod']),
		tag('16x', 'Resolution', ['resourcepack']),
		tag('1.21', '', [], 'game_version')
	];
	const seen = (kind: 'mod' | 'resourcepack' | null) =>
		filters(all, kind).map(([heading, tags]) => [heading, tags.map((t) => t.id)]);
	expect(seen('mod')).toEqual([['Category', ['magic', 'food']]]);
	expect(seen('resourcepack')).toEqual([
		['Feature', ['fonts']],
		['Resolution', ['16x']]
	]);
	expect(seen(null).map(([heading]) => heading)).toEqual(['Category', 'Feature', 'Resolution']);
});

test('a lease in words', () => {
	const now = 1_800_000_000_000;
	const lease = (state: 'valid' | 'expired', hours: number) => ({
		state,
		handle: 'KitsuneFox',
		expires_at: now / 1000 + hours * 3600
	});
	const week = aboutLease(lease('valid', 24 * 7), now);
	expect([week.valid, week.soon]).toEqual([true, false]);
	expect(week.words).toStartWith('Confirmed by ModKitsu until ');
	expect(aboutLease(lease('valid', 24), now).soon).toBe(false);
	const soon = aboutLease(lease('valid', 5), now);
	expect([soon.valid, soon.soon]).toEqual([true, true]);
	expect(soon.words).toStartWith('Ends in 5 h.');
	// It ended while the page was open.
	const over = aboutLease(lease('valid', 0), now);
	expect([over.valid, over.soon]).toEqual([false, false]);
	expect(over.words).toStartWith('Expired on ');
	expect(aboutLease(lease('expired', -1), now).valid).toBe(false);
	for (const state of ['account_mismatch', 'invalid_signature', null] as const) {
		const none = aboutLease({ state, handle: null, expires_at: null }, now);
		expect(none.valid).toBe(false);
		expect(none.words).toMatch(/sync/);
	}
	expect(aboutLease(null, now).valid).toBe(false);
});
