import { expect, test } from 'bun:test';
import { matching, ordered } from './relays.ts';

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

test('a column sorts the relays, in both directions, and those without a figure come last', () => {
	const some = [
		{ ...relays[0]!, players: 2, figures: { cpu_percent: 9 } },
		{ ...relays[1]!, players: 5, figures: undefined },
		{ ...relays[0]!, name: 'ams', players: 5, figures: { cpu_percent: 3 } }
	];
	const order = (by: string, down = false) => ordered(some, by, down).map((r) => r.name);
	expect(order('Name')).toEqual(['ams', 'fra', 'jkt-1']);
	expect(order('Players', true)).toEqual(['ams', 'fra', 'jkt-1']);
	expect(order('Processor')).toEqual(['ams', 'jkt-1', 'fra']);
	expect(order('Processor', true)).toEqual(['jkt-1', 'ams', 'fra']);
	expect(order('nothing')).toEqual(['jkt-1', 'fra', 'ams']);
});
