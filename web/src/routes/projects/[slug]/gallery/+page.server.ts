import { picture } from '#lib/server/images.ts';

export async function load(event) {
	const { project } = await event.parent();
	return {
		images: project.gallery.map((sha512) => ({
			sha512,
			cover: picture(sha512, 'cover')!,
			full: picture(sha512, 'full')!
		}))
	};
}
