import { expect, test } from 'bun:test';
import { matching } from './relays.ts';

const relays = [
	{ name: 'jkt-1', country: 'ID', online: true, address: 'a.example:25560' },
	{ name: 'fra', country: 'DE', online: false, address: 'b.example:25560' }
];
const names = (words: string, state: 'all' | 'online' | 'offline' = 'all') =>
	matching(relays, words, state).map((r) => r.name);

test('relays are found by name, country or address, and by whether they answer', () => {
	expect(names('')).toEqual(['jkt-1', 'fra']);
	expect(names('indonesia')).toEqual(['jkt-1']);
	expect(names(' B.EXAMPLE ')).toEqual(['fra']);
	expect(names('', 'offline')).toEqual(['fra']);
	expect(names('jkt', 'offline')).toEqual([]);
});
