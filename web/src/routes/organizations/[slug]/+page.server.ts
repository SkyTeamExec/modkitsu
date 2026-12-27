import { atLeast, ROLES } from '#lib/content.ts';
import { api, ok } from '#lib/server/api.ts';
import { picture } from '#lib/server/images.ts';
import { people } from '#lib/server/names.ts';
import { organization } from '#lib/server/organizations.ts';
import { cards } from '#lib/server/cards.ts';
import { isStaff, me } from '#lib/server/session.ts';

export async function load(event) {
	const found = await organization(event, event.params.slug);
	const members = found.members.filter((m) => m.accepted);
	const cursor = event.url.searchParams.get('cursor') ?? undefined;
	const [projects, names, viewer] = await Promise.all([
		ok(api(event).GET('/v1/projects', { params: { query: { organization: found.id, cursor } } })),
		people(
			event,
			members.map((m) => m.user_id)
		),
		me(event)
	]);
	return {
		organization: {
			slug: found.slug,
			name: found.name,
			summary: found.summary,
			created_at: found.created_at
		},
		icon: picture(found.icon, 'logo'),
		members: members.flatMap(({ user_id, role }) => {
			const person = names[user_id];
			if (!person) return [];
			const { id, username, avatar_url } = person;
			const name = person.display_name || username;
			return [{ id, username, avatar_url, name, role: ROLES[role].split(':')[0]! }];
		}),
		manages:
			atLeast(found.member_role, 'maintainer') || (!!viewer && 'role' in viewer && isStaff(viewer.role)),
		projects: await cards(event, projects.items),
		next: projects.next_cursor
	};
}
