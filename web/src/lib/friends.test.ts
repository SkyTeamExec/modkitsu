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

test('who asks comes first, then who is there, then the others, then who has not answered', () => {
	expect(names(arranged(everybody, 'all', ''))).toEqual(['bo', 'cy', 'dee', 'zed', 'Amy']);
});

test('a tab and what is typed narrow the list', () => {
	expect(names(arranged(everybody, 'online', ''))).toEqual(['cy']);
	expect(names(arranged(everybody, 'requests', ''))).toEqual(['bo', 'Amy']);
	expect(names(arranged(everybody, 'all', ' AM '))).toEqual(['Amy']);
});
