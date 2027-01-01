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
export type Tab = 'all' | 'online' | 'offline' | 'requests';

const asking = (p: Person) => p.state === 'asks' || p.state === 'asked';
const here = (p: Person) => p.online && p.state === 'friend';

/** Who asks and who was asked stand only under requests. */
export const inTab = (p: Person, tab: Tab) =>
	tab === 'requests' ? asking(p) : !asking(p) && (tab === 'all' || here(p) === (tab === 'online'));

const rank = (p: Person) => (p.state === 'asks' || here(p) ? 0 : 1);

/** Those of a tab whose name holds the words: those to answer or to play with first. */
export function arranged<P extends Person>(people: P[], tab: Tab, words: string): P[] {
	const wanted = words.trim().toLowerCase();
	return people
		.filter((p) => inTab(p, tab) && p.name.toLowerCase().includes(wanted))
		.sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}
