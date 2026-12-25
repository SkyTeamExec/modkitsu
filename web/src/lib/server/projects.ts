import { error, type RequestEvent } from '@sveltejs/kit';
import { api, ok, type SearchItem, type Version } from '#lib/server/api.ts';
import { picture } from '#lib/server/images.ts';
import { signedIn } from '#lib/server/session.ts';

type Event = Pick<RequestEvent, 'cookies' | 'getClientAddress'>;

export const listed = (item: SearchItem) => ({ ...item, picture: picture(item.icon, 'icon') });
export type Listed = ReturnType<typeof listed>;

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

/** The version to offer: the newest release that fits, or the newest beta or alpha. */
export function bestVersion(versions: Version[], gameVersion: string, loader: string): Version | undefined {
	const fits = versions.filter(
		(v) =>
			v.status === 'published' &&
			(!gameVersion || v.game_versions.includes(gameVersion)) &&
			(!loader || v.loaders.includes(loader))
	);
	return fits.find((v) => v.channel === 'release') ?? fits[0];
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
