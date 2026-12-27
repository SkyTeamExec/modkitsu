import { picture } from '#lib/server/images.ts';
import { managedOrganization } from '#lib/server/organizations.ts';

export async function load(event) {
	const { organization: found, role, moderates } = await managedOrganization(event);
	return {
		organization: {
			...{ id: found.id, slug: found.slug, name: found.name, summary: found.summary, sha512: found.icon },
			...{ created_at: found.created_at, members: found.members }
		},
		...{ icon: picture(found.icon, 'logo'), role, moderates }
	};
}
