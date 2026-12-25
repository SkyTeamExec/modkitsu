import { fail } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

/** The form action `complete` that lib/upload.ts calls once the file has been sent. */
export async function complete(event: Parameters<typeof signedIn>[0]) {
	const { csrf } = await signedIn(event);
	const { id } = read(await event.request.formData(), 'id');
	const { data, problem } = await attempt(
		api(event).POST('/v1/uploads/{id}/complete', { params: { header: csrf, path: { id } } })
	);
	if (problem) return fail(problem.status, { problem });
	return { sha512: data!.sha512 };
}
