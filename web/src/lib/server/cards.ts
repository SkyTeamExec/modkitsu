import type { RequestEvent } from '@sveltejs/kit';
import { api, type Project } from '#lib/server/api.ts';
import { picture } from '#lib/server/images.ts';
import { people } from '#lib/server/names.ts';
import { listed, part, type Row } from '#lib/server/projects.ts';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress'>;
type Maker = { name: string; href: string };

const fresh = 60_000;
const known = new Map<string, { at: number; maker: Maker }>();

/** What people are called, by id. The same few makers fill most lists, so an answer does for a minute. */
async function makers(event: Event, ids: string[]) {
	const now = Date.now();
	const old = (id: string) => now - (known.get(id)?.at ?? -Infinity) > fresh;
	const found = await people(event, ids.filter(old));
	// shortcut: forgets everybody at once when it is full, drop the oldest if that shows up as load.
	if (known.size > 5000) known.clear();
	for (const [id, person] of Object.entries(found)) {
		if (person)
			known.set(id, {
				at: now,
				maker: { name: person.display_name || person.username, href: `/users/${person.username}` }
			});
		else if (person === null) known.delete(id);
	}
	return known;
}

/** How many people follow each project; nothing while that is unknown. */
export async function followers(event: Event, project: string[]): Promise<Record<string, number>> {
	if (!project.length) return {};
	const data = await part('community', api(event).GET('/v1/followers', { params: { query: { project } } }));
	return Object.fromEntries(data?.items.map((i) => [i.project_id, i.followers]) ?? []);
}

/** Public and unlisted projects by id, up to a hundred, in the order of `id`. */
export async function byIds(event: Event, id: string[]): Promise<Project[]> {
	if (!id.length) return [];
	const data = await part('catalog', api(event).GET('/v1/projects', { params: { query: { id } } }));
	const found = new Map(data?.items.map((p) => [p.id, p]));
	return id.flatMap((one) => found.get(one) ?? []);
}

/**
 * What a card shows of each project: what `listed` gives, who made it, how many follow it and a
 * picture of it. All of that is extra: a list opens without what cannot be found just now.
 */
export async function cards(event: Event, rows: (Row | Project)[]) {
	const ids = rows.map((r) => r.id);
	const whole = (r: Row | Project): r is Project => 'authors' in r && 'gallery' in r;
	// Search does not know who made a project.
	const [projects, counts] = await Promise.all([
		rows.every(whole) ? (rows as Project[]) : byIds(event, ids),
		followers(event, ids)
	]);
	const names = await makers(
		event,
		projects.flatMap((p) => (!p.organization && p.authors?.[0]) || [])
	);
	const at = new Map(projects.map((p) => [p.id, p]));
	return rows.map((row) => {
		const p = at.get(row.id);
		const by: Maker | undefined = p?.organization
			? { name: p.organization.name, href: `/organizations/${p.organization.slug}` }
			: names.get(p?.authors?.[0] ?? '')?.maker;
		return {
			...listed(row),
			by,
			visibility: p?.visibility,
			followers: counts[row.id],
			scene: picture(p?.gallery[0] ?? '', 'cover')
		};
	});
}
export type Card = Awaited<ReturnType<typeof cards>>[number];
