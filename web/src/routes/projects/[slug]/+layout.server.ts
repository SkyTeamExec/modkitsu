import { picture } from '#lib/server/images.ts';
import { project } from '#lib/server/projects.ts';

export async function load(event) {
	const found = await project(event, event.params.slug);
	return { project: found, icon: picture(found.icon, 'icon') };
}
