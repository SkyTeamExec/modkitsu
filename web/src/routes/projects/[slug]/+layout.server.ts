import { api } from '#lib/server/api.ts';
import { picture } from '#lib/server/images.ts';
import { project } from '#lib/server/projects.ts';
import { me } from '#lib/server/session.ts';
import { recordView } from '#lib/server/views.ts';

export async function load(event) {
	const found = await project(event, event.params.slug);
	recordView(event, found);
	const session = await me(event);
	const viewer = session && !('mfa_required' in session) ? session : null;
	// Only a public or unlisted project can be followed.
	const open = found.visibility === 'public' || found.visibility === 'unlisted';
	const follow =
		open && viewer
			? await api(event)
					.GET('/v1/projects/{id}/follow', { params: { path: { id: found.id } } })
					.catch(() => undefined)
			: undefined;
	return {
		project: found,
		icon: picture(found.icon, 'icon'),
		open,
		signedIn: !!viewer,
		following: follow?.data?.following
	};
}
