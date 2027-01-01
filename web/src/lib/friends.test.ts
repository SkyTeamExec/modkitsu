import { expect, test } from 'bun:test';
import { arranged, asker, seen, type Person } from './friends.ts';

const p = (name: string, state: Person['state'], online = false): Person => ({
	key: name,
	name,
	about: '',
	state,
	online
});
const everybody = [
	p('zed', 'friend'),
	p('Amy', 'asked'),
	p('bo', 'asks'),
	p('cy', 'friend', true),
	p('dee', 'game')
];
const names = (list: Person[]) => list.map((x) => x.name);

test('when somebody was there, in the largest unit that fits', () => {
	const now = Date.parse('2027-01-02T12:00:00Z');
	expect(seen('2027-01-02T11:59:30Z', now)).toBe('Seen just now');
	expect(seen('2027-01-02T11:55:00Z', now)).toBe('Seen 5 minutes ago');
	expect(seen('2027-01-02T09:00:00Z', now)).toBe('Seen 3 hours ago');
	expect(seen('2026-12-31T12:00:00Z', now)).toBe('Seen 2 days ago');
	expect(seen(null, now)).toBe('Offline');
});

test('a notice of a request names who asks', () => {
	expect(asker({ kind: 'friend', link: '/friends?from=abc' })).toBe('abc');
	expect(asker({ kind: 'friend', link: '/friends?world=ABCD2345' })).toBe('');
	expect(asker({ kind: 'comment', link: '/friends?from=abc' })).toBe('');
});

test('all are the friends, those who are there first, and no requests', () => {
	expect(names(arranged(everybody, 'all', ''))).toEqual(['cy', 'dee', 'zed']);
});

test('a tab and what is typed narrow the list', () => {
	expect(names(arranged(everybody, 'online', ''))).toEqual(['cy']);
	expect(names(arranged(everybody, 'offline', ''))).toEqual(['dee', 'zed']);
	expect(names(arranged(everybody, 'requests', ''))).toEqual(['bo', 'Amy']);
	expect(names(arranged(everybody, 'all', ' ZE '))).toEqual(['zed']);
});
