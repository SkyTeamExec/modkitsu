import { error, type RequestEvent } from '@sveltejs/kit';
import { api, ok, type SearchItem, type Version } from '#lib/server/api.ts';
import { bestVersion, newestFirst, type ProjectType } from '#lib/content.ts';
import { picture } from '#lib/server/images.ts';
import { signedIn } from '#lib/server/session.ts';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress'>;

export type Row = Pick<
	SearchItem,
	'id' | 'slug' | 'title' | 'summary' | 'icon' | 'downloads' | 'updated_at'
> & {
	type: string;
	/** Only search knows these. */
	loaders?: string[];
	game_versions?: string[];
	categories: string[];
};
/** What a list shows of a project, from search or from catalog. */
export const listed = (item: Row) => ({
	...{ id: item.id, slug: item.slug, type: item.type as ProjectType, title: item.title },
	...{ summary: item.summary, downloads: item.downloads, updated_at: item.updated_at },
	...{ loaders: item.loaders ?? [], game_versions: item.game_versions ?? [] },
	categories: item.categories,
	picture: picture(item.icon, 'icon')
});
export type Listed = ReturnType<typeof listed>;

/** A part of a page that may be missing while the service behind it is down: null then. */
export async function part<T>(name: string, call: Promise<{ data?: T }>): Promise<T | null> {
	try {
		return (await call).data ?? null;
	} catch (cause) {
		console.error(`${name} unavailable`, cause);
		return null;
	}
}
type Query = { type?: ProjectType; limit: number; page?: number };
/** The most downloaded projects of all time. */
export async function top(event: Event, query: Query) {
	const data = await part(
		'search',
		api(event).GET('/v1/search', { params: { query: { ...query, sort: 'downloads' } } })
	);
	return data && { items: data.items.map(listed), total: data.total ?? data.items.length };
}
/** The most downloaded projects of the last seven days, with how often. */
export async function trending(event: Event, query: Omit<Query, 'page'>) {
	const data = await part(
		'catalog',
		api(event).GET('/v1/projects', { params: { query: { ...query, sort: 'trending' } } })
	);
	return data?.items.map((p) => ({ ...listed(p), downloads: p.downloads_week ?? 0 })) ?? null;
}
/** What changed last, as search has it. */
export async function recent(event: Event, limit: number) {
	const data = await part(
		'search',
		api(event).GET('/v1/search', { params: { query: { sort: 'updated', limit } } })
	);
	return data?.items ?? null;
}

/**
 * All versions, newest first.
 * ponytail: the API cannot filter versions, so this reads the newest 500;
 * add game_version and loader to GET /v1/projects/{id}/versions when a project passes that.
 */
export async function allVersions(event: Event, id: string): Promise<Version[]> {
	const versions: Version[] = [];
	let cursor: string | undefined;
	for (let page = 0; page < 5; page++) {
		const { items, next_cursor } = await ok(
			api(event).GET('/v1/projects/{id}/versions', {
				params: { path: { id }, query: { limit: 100, cursor } }
			})
		);
		versions.push(...items);
		if (!next_cursor) break;
		cursor = next_cursor;
	}
	return versions;
}

/**
 * What the published versions of a project run on, or null while that is unknown.
 * ponytail: looks at the newest 100; let catalog keep the sums when a project passes that.
 */
export async function published(event: Event, id: string) {
	const data = await part(
		'catalog',
		api(event).GET('/v1/projects/{id}/versions', { params: { path: { id }, query: { limit: 100 } } })
	);
	if (!data) return null;
	const out = data.items.filter((v) => v.status === 'published');
	const newest = bestVersion(out, '', '');
	return {
		...runsOn(out),
		/** The projects that the newest release does not work without. */
		needs: newest?.dependencies.filter((d) => d.kind === 'required') ?? [],
		offers: offers(out)
	};
}
/** Of the published versions those that the download dialog can come to, and what it shows of them. */
export function offers(versions: Version[]) {
	const { gameVersions, loaders } = runsOn(versions);
	const best = new Set(gameVersions.flatMap((g) => loaders.map((l) => bestVersion(versions, g, l))));
	return versions
		.filter((v) => best.has(v) && v.files.length)
		.map(({ id, version_number, status, channel, game_versions, loaders, files, dependencies }) => {
			const { sha512, filename, size_bytes } = files.find((f) => f.is_primary) ?? files[0]!;
			return {
				...{ id, version_number, status, channel, game_versions, loaders },
				file: { sha512, filename, size_bytes },
				needs: dependencies
					.filter((d) => d.kind === 'required')
					.map(({ project_slug, project_title }) => ({ project_slug, project_title }))
			};
		});
}
export type Offer = ReturnType<typeof offers>[number];
export function runsOn(versions: Pick<Version, 'game_versions' | 'loaders' | 'side'>[]) {
	const sides = new Set(versions.map((v) => v.side));
	return {
		gameVersions: newestFirst([...new Set(versions.flatMap((v) => v.game_versions))]),
		loaders: [...new Set(versions.flatMap((v) => v.loaders))].sort(),
		// One version for the client and one for the server is not the same as one for both.
		side: sides.size === 1 ? [...sides][0]! : null
	};
}

export async function project(event: Event, slug: string) {
	// A slug can hold nothing else; do not ask for what cannot exist.
	if (!/^[a-z0-9-]{3,64}$/.test(slug)) error(404, 'Not found');
	return ok(api(event).GET('/v1/projects/{slug}', { params: { path: { slug } } }));
}

/** The project of a dashboard page or form and who asks, for the project's team only. */
export async function managed(event: Parameters<typeof signedIn>[0] & { params: { slug: string } }) {
	const session = await signedIn(event);
	const found = await project(event, event.params.slug);
	const { member_role: role } = found;
	if (!role) error(404, 'Not found');
	return { ...session, project: found, role };
}
