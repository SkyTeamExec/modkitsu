import { seen, type Person } from '#web/lib/friends.ts';
import type { Friend, GameFriend } from './api.ts';

const doing = (f: Friend) =>
	f.state === 'asks'
		? 'Wants to be your friend'
		: f.state === 'asked'
			? 'Has not answered yet'
			: !f.online
				? seen(f.last_seen)
				: f.playing
					? `Playing ${f.playing}`
					: 'Online';

/** Everybody of every account in one list. Which account knows them is said only where there is more
 * than one. */
export function together(
	mine: Friend[],
	game: GameFriend[],
	accounts: { id: string; username: string }[],
	microsoft: number
): (Person & { mine?: Friend })[] {
	const through = (f: Friend) => {
		const who = accounts.length > 1 && accounts.find((a) => a.id === f.via)?.username;
		if (!who) return '';
		return f.state === 'asks' ? `, as ${who}` : ` · with ${who}`;
	};
	return [
		...mine.map((f) => ({
			key: f.user_id,
			name: f.nickname || f.name,
			about: (f.nickname ? `${f.name} · ` : '') + doing(f) + through(f),
			online: f.online,
			state: f.state,
			mine: f
		})),
		...game.map((f) => ({
			key: `game ${f.uuid}`,
			name: f.name,
			about: microsoft > 1 ? `Minecraft friend of ${f.via}` : 'Minecraft friend',
			online: false,
			state: 'game' as const
		}))
	];
}
