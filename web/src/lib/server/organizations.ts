import { error, type RequestEvent } from '@sveltejs/kit';
import { atLeast } from '#lib/content.ts';
import { api, ok } from '#lib/server/api.ts';
import { isStaff, signedIn } from '#lib/server/session.ts';

/** Any visitor may see it; its owners also see who is invited. */
export function organization(event: Pick<RequestEvent, 'cookies' | 'getClientAddress'>, slug: string) {
	// A slug can hold nothing else; do not ask for what cannot exist.
	if (!/^[a-z0-9-]{3,64}$/.test(slug)) error(404, 'Not found');
	return ok(api(event).GET('/v1/organizations/{slug}', { params: { path: { slug } } }));
}

/** For its settings: maintainers, and moderators, who can only dissolve it. */
export async function managedOrganization(
	event: Parameters<typeof signedIn>[0] & { params: { slug: string } }
) {
	const session = await signedIn(event);
	const found = await organization(event, event.params.slug);
	const role = found.member_role;
	const moderates = isStaff(session.role) && !!session.mfa_passed;
	if (!atLeast(role, 'maintainer') && !moderates) error(404, 'Not found');
	return { ...session, organization: found, role, moderates };
}
