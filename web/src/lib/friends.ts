export type Person = {
	key: string;
	name: string;
	about: string;
	online: boolean;
	/** game: added in Minecraft, so only listed. */
	state: 'friend' | 'asked' | 'asks' | 'game';
	avatar?: string;
	href?: string;
};
export type Tab = 'all' | 'online' | 'requests';

const rank = (p: Person) => (p.state === 'asks' ? 0 : p.state === 'asked' ? 3 : p.online ? 1 : 2);

export const inTab = (p: Person, tab: Tab) =>
	tab === 'all' ||
	(tab === 'online' ? p.online && p.state === 'friend' : p.state === 'asks' || p.state === 'asked');

/** Those of a tab whose name holds the words, the most pressing first. */
export function arranged<P extends Person>(people: P[], tab: Tab, words: string): P[] {
	const wanted = words.trim().toLowerCase();
	return people
		.filter((p) => inTab(p, tab) && p.name.toLowerCase().includes(wanted))
		.sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}
