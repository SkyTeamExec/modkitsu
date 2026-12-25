import { picture } from '#lib/server/images.ts';
import { managed } from '#lib/server/projects.ts';

export async function load(event) {
	const { project, role } = await managed(event);
	return { project, role, icon: picture(project.icon, 'icon') };
}
