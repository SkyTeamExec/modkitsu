import { expect, test } from 'bun:test';
import { arranged, type Person } from './friends.ts';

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

test('all are the friends, those who are there first, and no requests', () => {
	expect(names(arranged(everybody, 'all', ''))).toEqual(['cy', 'dee', 'zed']);
});

test('a tab and what is typed narrow the list', () => {
	expect(names(arranged(everybody, 'online', ''))).toEqual(['cy']);
	expect(names(arranged(everybody, 'offline', ''))).toEqual(['dee', 'zed']);
	expect(names(arranged(everybody, 'requests', ''))).toEqual(['bo', 'Amy']);
	expect(names(arranged(everybody, 'all', ' ZE '))).toEqual(['zed']);
});
