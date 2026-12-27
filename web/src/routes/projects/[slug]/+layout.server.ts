import { api } from '#lib/server/api.ts';
import { followers } from '#lib/server/cards.ts';
import { collections } from '#lib/server/collections.ts';
import { picture, shared } from '#lib/server/images.ts';
import { people } from '#lib/server/names.ts';
import { published, project } from '#lib/server/projects.ts';
import { me } from '#lib/server/session.ts';
import { tags } from '#lib/server/tags.ts';
import { recordView } from '#lib/server/views.ts';

export async function load(event) {
	const found = await project(event, event.params.slug);
	recordView(event, found);
	const session = await me(event);
	const viewer = session && !('mfa_required' in session) ? session : null;
	// Only a public or unlisted project can be followed.
	const open = found.visibility === 'public' || found.visibility === 'unlisted';
	const versions = published(event, found.id);
	const names = people(event, found.authors ?? []);
	const count = open ? followers(event, [found.id]) : undefined;
	const kept = open && viewer ? collections(event, viewer.id, found.id) : undefined;
	const follow =
		open && viewer
			? await api(event)
					.GET('/v1/projects/{id}/follow', { params: { path: { id: found.id } } })
					.catch(() => undefined)
			: undefined;
	const known = found.disclosures.length ? await tags(event, 'disclosure') : [];
	return {
		project: found,
		organization: found.organization && {
			...found.organization,
			icon: picture(found.organization.icon, 'icon')
		},
		disclosures: found.disclosures.map(({ id, note }) => {
			const tag = known.find((t) => t.id === id);
			return { id, note, name: tag?.name ?? id, about: tag?.description ?? '' };
		}),
		authors: Object.values(await names).flatMap((person) =>
			person ? [{ ...person, name: person.display_name || person.username }] : []
		),
		icon: picture(found.icon, 'logo'),
		scene: picture(found.gallery[0] ?? '', 'full'),
		card: shared(found.title, found.icon, found.gallery[0]),
		fits: await versions,
		open,
		signedIn: !!viewer,
		followers: (await count)?.[found.id],
		collections: (await kept) ?? undefined,
		following: follow?.data?.following
	};
}
