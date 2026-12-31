import { expect, test } from 'bun:test';
import { crowd, siteOf, uptime } from './play.ts';

test('how long a server runs is said in its largest part', () => {
	const now = Date.parse('2026-12-31T12:00:00Z');
	const since = (iso: string) => uptime(iso, now);
	expect(since('2026-12-31T11:59:30Z')).toBe('Just started');
	expect(since('2026-12-31T11:59:00Z')).toBe('1 minute');
	expect(since('2026-12-31T09:30:00Z')).toBe('2 hours');
	expect(since('2026-12-28T11:00:00Z')).toBe('3 days');
	expect(uptime(null)).toBe('');
	// The clock of the node may be ahead.
	expect(since('2026-12-31T12:05:00Z')).toBe('');
});

test('links are named after their site', () => {
	expect(siteOf('https://www.youtube.com/@kebun')).toBe('YouTube');
	expect(siteOf('https://kebun.example.net/a')).toBe('kebun.example.net');
});

test('players are whole people', () => {
	expect(crowd({ players: 2, players_most: 20 })).toBe('2 of 20');
	expect(crowd({ players: 0, players_most: 0 })).toBe('0');
});
