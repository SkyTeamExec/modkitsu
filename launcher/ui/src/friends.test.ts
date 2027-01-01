import { expect, test } from 'bun:test';
import { together } from './friends.ts';

const f = (user_id: string, name: string, state: 'friend' | 'asked' | 'asks', online = false, via = 'a') => ({
	user_id,
	name,
	state,
	online,
	playing: '',
	code: '',
	via
});

test('friends of every account and of the game are one list', () => {
	const accounts = [
		{ id: 'a', username: 'amy' },
		{ id: 'b', username: 'ben' }
	];
	const groups = together(
		[f('1', 'zed', 'friend'), f('2', 'bo', 'asks', false, 'b'), f('3', 'cy', 'friend', true)],
		[{ uuid: 'u', name: 'Dee', via: 'Kit' }],
		accounts,
		1
	);
	expect(groups.map(([title, people]) => [title, people.map((p) => p.name)])).toEqual([
		['Asking you', ['bo']],
		['Online', ['cy']],
		['Others', ['Dee', 'zed']]
	]);
	expect(groups[0]![1][0]!.about).toBe('Wants to be your friend, as ben');
	expect(groups[2]![1][0]!.about).toBe('Minecraft friend');
	expect(groups[2]![1][1]!.about).toBe('Offline · with amy');
});
