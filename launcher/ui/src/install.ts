import { toast } from '#web/lib/toast.svelte.ts';
import { api, type Instance, type Project, type Release } from './api.ts';
import { act, go, keep } from './state.svelte.ts';

type Of = Pick<Project, 'id' | 'source' | 'title'>;

export const add = (to: Instance, project: Of, release?: Release) =>
	act(`add ${project.id}`, async () => {
		const before = to.items.length;
		const now = await api.add({
			id: to.id,
			source: project.source,
			project: project.id,
			...(release && { release: release.id })
		});
		keep(now);
		const more = now.items.length - before - 1;
		toast(`${project.title} is in ${to.name}` + (more > 0 ? `, with ${more} more that it needs` : ''));
	});

export const installPack = (project: Of, release?: Release) =>
	act(`add ${project.id}`, async () => {
		const made = await api.installPack({
			source: project.source,
			project: project.id,
			...(release && { release: release.id })
		});
		keep(made);
		go({ page: 'instance', id: made.id });
	});
