import { error, json } from '@sveltejs/kit';
import { api, ok } from '#lib/server/api.ts';
import { outside, picture } from '#lib/server/images.ts';
import { markdown } from '#lib/server/markdown.ts';
import { people } from '#lib/server/names.ts';

/** What only this site can add to a project the launcher shows: its text as safe HTML, whose images come
 * through our server as on our own pages, and for one of ours its screenshots and who made it. */
export async function GET(event) {
	const { source, id } = event.params;
	event.setHeaders({ 'cache-control': 'public, max-age=300' });
	if (source === 'modrinth' || source === 'curseforge') {
		const { body_md = '' } = await ok(
			api(event).GET('/v1/content/{source}/projects/{id}', { params: { path: { source, id } } })
		);
		return json({ html: markdown(body_md, outside), gallery: [], authors: [] });
	}
	if (source !== 'modkitsu') error(404, 'Not found');
	const project = await ok(api(event).GET('/v1/projects/{slug}', { params: { path: { slug: id } } }));
	const authors = project.authors ?? [];
	const known = await people(event, authors);
	return json({
		html: markdown(project.body_md, outside),
		gallery: project.gallery.map((hash) => ({
			url: picture(hash, 'full')!.webp,
			title: '',
			description: ''
		})),
		authors: authors.flatMap((who) => known[who]?.display_name || known[who]?.username || [])
	});
}
