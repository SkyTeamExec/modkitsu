import { expect, test } from 'bun:test';
import { together } from './friends.ts';

const f = (user_id: string, name: string, state: 'friend' | 'asked' | 'asks', via = 'a') => ({
	user_id,
	name,
	state,
	online: false,
	playing: '',
	code: '',
	nickname: '',
	last_seen: null,
	via
});

test('friends of every account and of the game are one list', () => {
	const accounts = [
		{ id: 'a', username: 'amy' },
		{ id: 'b', username: 'ben' }
	];
	const people = together(
		[f('1', 'zed', 'friend'), f('2', 'bo', 'asks', 'b')],
		[{ uuid: 'u', name: 'Dee', via: 'Kit' }],
		accounts,
		1
	);
	expect(people.map((p) => [p.name, p.state, p.about])).toEqual([
		['zed', 'friend', 'Offline · with amy'],
		['bo', 'asks', 'Wants to be your friend, as ben'],
		['Dee', 'game', 'Minecraft friend']
	]);
});
