import { fail, redirect } from '@sveltejs/kit';
import { api, attempt } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { managedOrganization } from '#lib/server/organizations.ts';
import { complete } from '#lib/server/upload.ts';

export const actions = {
	details: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const values = read(await event.request.formData(), 'name', 'summary');
		const { problem } = await attempt(
			api(event).PATCH('/v1/organizations/{id}', {
				params: { header: csrf, path: { id: organization.id } },
				body: values
			})
		);
		if (problem) return fail(problem.status, { details: { problem, values } });
	},
	begin: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { filename, size } = read(await event.request.formData(), 'filename', 'size');
		const { data, problem } = await attempt(
			api(event).POST('/v1/organizations/{id}/uploads', {
				params: { header: csrf, path: { id: organization.id } },
				body: { filename, size_bytes: Number(size) }
			})
		);
		if (problem) return fail(problem.status, { problem });
		return { id: data!.id, url: data!.url };
	},
	complete,
	dissolve: async (event) => {
		const { csrf, organization } = await managedOrganization(event);
		const { problem } = await attempt(
			api(event).DELETE('/v1/organizations/{id}', {
				params: { header: csrf, path: { id: organization.id } }
			})
		);
		if (problem) return fail(problem.status, { dissolve: problem });
		redirect(303, '/organizations');
	}
};
