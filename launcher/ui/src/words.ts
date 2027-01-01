import { TYPES } from '#web/lib/content.ts';
import type { Instance, Item, Kind, Lease, Loader, Project, Source, Tag, Version } from './api.ts';
import type { View } from './state.svelte.ts';

export const KINDS = [
	['release', 'Releases'],
	['snapshot', 'Snapshots'],
	['old_beta', 'Beta'],
	['old_alpha', 'Alpha']
] as const;
export const LOADERS: Record<Loader, string> = {
	vanilla: 'None',
	fabric: 'Fabric',
	neoforge: 'NeoForge',
	forge: 'Forge',
	quilt: 'Quilt'
};
export const SITES: Record<Source, string> = {
	modkitsu: 'ModKitsu',
	modrinth: 'Modrinth',
	curseforge: 'CurseForge'
};
/** In the order of the site. */
export const CONTENT: Record<Kind, { one: string; many: string }> = TYPES;
/** What an instance can hold. Plugins are for servers, and a data pack belongs into one world. */
export const HELD: Kind[] = ['mod', 'resourcepack', 'shader'];

export const what = (i: Pick<Instance, 'game' | 'loader'>) =>
	i.loader === 'vanilla' ? `Minecraft ${i.game}` : `${LOADERS[i.loader]} ${i.game}`;

export const ofKind = (versions: Version[], kind: string) => versions.filter((v) => v.kind === kind);

/** "3 h 20 min". */
export function duration(seconds: number): string {
	const minutes = Math.floor(seconds / 60);
	if (minutes < 1) return 'less than a minute';
	const hours = Math.floor(minutes / 60);
	return [hours && `${hours} h`, minutes % 60 && `${minutes % 60} min`].filter(Boolean).join(' ');
}

/** What the lease of the offline name means now, and whether it ends within a day. */
export function aboutLease(lease: Lease | null, now = Date.now()) {
	const left = (lease?.expires_at ?? 0) - now / 1000;
	const valid = lease?.state === 'valid' && left > 0;
	const soon = valid && left < 24 * 60 * 60;
	const at = new Date((lease?.expires_at ?? 0) * 1000).toLocaleString('en', {
		dateStyle: 'medium',
		timeStyle: 'short'
	});
	const words = () => {
		if (soon) return `Ends in ${duration(left)}. Re-sync while you have a connection.`;
		if (valid) return `Confirmed by ModKitsu until ${at}.`;
		if (lease?.state === 'account_mismatch')
			return 'The offline name here is not of the ModKitsu account that is signed in. Re-sync to get yours.';
		if (lease?.state === 'invalid_signature')
			return 'The offline name here was not signed by ModKitsu. Re-sync to get yours.';
		if (lease?.state) return `Expired on ${at}. Re-sync to play offline again.`;
		return 'No offline name here yet. ModKitsu gives you yours when you sync.';
	};
	return { valid, soon, words: words() };
}

export type Sample = { at: number; done: number };
/** Bytes a second over the last samples, or 0 while that is not known. */
export function speed(samples: Sample[]): number {
	const [first, last] = [samples[0], samples.at(-1)];
	if (!first || !last || last.at - first.at < 900) return 0;
	return Math.max(0, ((last.done - first.done) / (last.at - first.at)) * 1000);
}
/** "about 2 min left", rounded so that it does not flicker. */
export function left(bytes: number, speed: number): string {
	if (!speed || bytes <= 0) return '';
	const seconds = bytes / speed;
	return seconds < 60
		? `about ${Math.max(5, Math.ceil(seconds / 5) * 5)} s left`
		: `about ${Math.ceil(seconds / 60)} min left`;
}

/** The categories for this kind of project, or for any, under their headings. */
export function filters(tags: Tag[], kind: Kind | null): [heading: string, tags: Tag[]][] {
	const groups = new Map<string, Tag[]>();
	for (const tag of tags) {
		if (tag.kind !== 'category' || (kind && !tag.types.includes(kind))) continue;
		const heading = tag.heading || 'Category';
		groups.set(heading, [...(groups.get(heading) ?? []), tag]);
	}
	return [...groups];
}

const shares = (a: { marks: string[] }, b: { marks: string[] }) => a.marks.some((m) => b.marks.includes(m));

/** More results after those shown. What a later page has from another site joins the card it belongs to. */
export function join(shown: Project[], more: Project[]): Project[] {
	const all = [...shown];
	for (const p of more) {
		const at = all.findIndex(
			(q) =>
				p.sources.every((a) => q.sources.some((b) => b.source === a.source && b.id === a.id)) ||
				(shares(p, q) && !p.sources.some((a) => q.sources.some((b) => b.source === a.source)))
		);
		if (at < 0) all.push(p);
		else {
			const { sources, marks } = all[at]!;
			const fresh = p.sources.filter((a) => !sources.some((b) => b.source === a.source));
			all[at] = {
				...all[at]!,
				downloads: Math.max(all[at]!.downloads, p.downloads),
				sources: [...sources, ...fresh],
				marks: [...new Set([...marks, ...p.marks])]
			};
		}
	}
	return all;
}

/** The item of an instance that is this project, from whichever site it came. */
export const there = (items: Item[], p: Pick<Project, 'sources' | 'marks'>) =>
	items.find((i) => p.sources.some((s) => s.id === i.project) || shares(i, p));

/** The page of the launcher's own that shows what an address on ModKitsu does, if there is one. */
export function inside({ pathname, searchParams }: URL): View | undefined {
	if (pathname === '/') return { page: 'home' };
	if (pathname === '/settings/skins') return { page: 'skins' };
	if (pathname === '/search') {
		const kind = searchParams.get('type') ?? '';
		const words = searchParams.get('q') ?? undefined;
		return { page: 'discover', kind: Object.hasOwn(CONTENT, kind) ? (kind as Kind) : null, words };
	}
	const [, site, id] = /^\/projects\/(?:(modrinth|curseforge):)?([\w-]{1,64})\/?$/.exec(pathname) ?? [];
	return id ? { page: 'project', source: (site as Source | undefined) ?? 'modkitsu', id } : undefined;
}

/** The server a `modkitsu://server/<code>` link means, as its page on the site. */
export function invited(link: string): string | undefined {
	const code = /^modkitsu:\/\/server\/([\w-]{1,64})\/?$/i.exec(link)?.[1];
	return code && `/play/${code}`;
}

/** The code of a `modkitsu://world/<code>` link: a world of a friend. The launcher asks before it joins. */
export function invitedWorld(link: string): string | undefined {
	return /^modkitsu:\/\/world\/([A-Z0-9]{8})\/?$/i.exec(link)?.[1];
}

/** The instance and key of a `modkitsu://play/<instance>/<key>` link, as a shortcut on the desktop has it. */
export function playing(link: string): { id: string; key: string } | undefined {
	const [, id, key] = /^modkitsu:\/\/play\/([\w-]{1,64})\/([\w-]{1,64})\/?$/i.exec(link) ?? [];
	return id && key ? { id, key } : undefined;
}

/** The project a `modkitsu://project/<name>` link means. A link only ever opens a page. */
export function linked(link: string): string | undefined {
	return /^modkitsu:\/\/project\/([\w-]{1,64})\/?$/i.exec(link)?.[1];
}
