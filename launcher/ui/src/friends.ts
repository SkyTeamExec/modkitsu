import type { Friend, GameFriend } from './api.ts';

export type Person = { key: string; name: string; about: string; online: boolean; mine?: Friend };

const doing = (f: Friend) =>
	f.state === 'asks'
		? 'Wants to be your friend'
		: f.state === 'asked'
			? 'Has not answered yet'
			: !f.online
				? 'Offline'
				: f.playing
					? `Playing ${f.playing}`
					: 'Online';

/** Everybody in one list: who asks, who is there, and the others. Which account knows them is said
 * only where there is more than one. */
export function together(
	mine: Friend[],
	game: GameFriend[],
	accounts: { id: string; username: string }[],
	microsoft: number
): [title: string, people: Person[]][] {
	const through = (f: Friend) => {
		const who = accounts.length > 1 && accounts.find((a) => a.id === f.via)?.username;
		if (!who) return '';
		return f.state === 'asks' ? `, as ${who}` : ` · with ${who}`;
	};
	const ours: Person[] = mine.map((f) => ({
		key: f.user_id,
		name: f.name,
		about: doing(f) + through(f),
		online: f.online,
		mine: f
	}));
	const theirs: Person[] = game.map((f) => ({
		key: `game ${f.uuid}`,
		name: f.name,
		about: microsoft > 1 ? `Minecraft friend of ${f.via}` : 'Minecraft friend',
		online: false
	}));
	const all = [...ours, ...theirs].sort((a, b) => a.name.localeCompare(b.name));
	const groups: [string, Person[]][] = [
		['Asking you', all.filter((p) => p.mine?.state === 'asks')],
		['Online', all.filter((p) => p.mine?.state === 'friend' && p.online)],
		['Others', all.filter((p) => p.mine?.state !== 'asks' && !(p.mine?.state === 'friend' && p.online))]
	];
	return groups.filter(([, people]) => people.length);
}
