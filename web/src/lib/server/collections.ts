import { api, attempt, type Collection } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { part } from '#lib/server/projects.ts';

type Event = Parameters<typeof api>[0];

/** The collections of a person that the visitor may see; with `project` each says whether it holds it. */
export async function collections(
	event: Event,
	owner: string,
	project?: string
): Promise<Collection[] | null> {
	const data = await part(
		'community',
		api(event).GET('/v1/collections', { params: { query: { owner, project } } })
	);
	return data?.items ?? null;
}

/** What the form of a collection holds. The API checks it. */
export function collectionForm(form: FormData) {
	const { visibility, ...rest } = read(form, 'name', 'description', 'visibility');
	return { ...rest, visibility: visibility as Collection['visibility'] };
}

export const createCollection = (
	event: Event,
	header: { 'X-CSRF-Token': string },
	body: { name: string; description?: string; visibility?: Collection['visibility'] }
) => attempt(api(event).POST('/v1/collections', { params: { header }, body }));
