import { expect, test } from 'bun:test';
import { grouped } from './friends.ts';

test('who asks comes first, then who is there, then the others by name', () => {
	const f = (name: string, state: 'friend' | 'asked' | 'asks', online = false) => ({ name, state, online });
	const { asks, online, others } = grouped([
		f('zed', 'friend'),
		f('amy', 'asked'),
		f('bo', 'asks'),
		f('cy', 'friend', true)
	]);
	expect(asks.map((x) => x.name)).toEqual(['bo']);
	expect(online.map((x) => x.name)).toEqual(['cy']);
	expect(others.map((x) => x.name)).toEqual(['amy', 'zed']);
});
