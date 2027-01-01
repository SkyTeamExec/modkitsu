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

const ago = new Intl.RelativeTimeFormat('en', { numeric: 'always' });
const units = [
	['day', 86_400],
	['hour', 3600],
	['minute', 60]
] as const;
/** When somebody who is not there was, if that is known. */
export function seen(at: string | null | undefined, now = Date.now()) {
	if (!at) return 'Offline';
	const seconds = (now - Date.parse(at)) / 1000;
	const unit = units.find(([, size]) => seconds >= size);
	return `Seen ${unit ? ago.format(-Math.floor(seconds / unit[1]), unit[0]) : 'just now'}`;
}

/** Who asks, of a notice that can be answered where it stands, or empty. */
export const asker = (n: { kind: string; link: string }) =>
	(n.kind === 'friend' && n.link.startsWith('/friends?from=') && n.link.slice('/friends?from='.length)) || '';
