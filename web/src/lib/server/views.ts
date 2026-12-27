import { ANALYTICS_URL, INGEST_TOKEN } from '$app/env/private';
import type { RequestEvent } from '@sveltejs/kit';
import type { Project } from '#lib/server/api.ts';

/**
 * Tells analytics that somebody is looking at a project's page, without making
 * the page wait. Only strangers to a project count, on pages anyone can see.
 */
export function recordView(
	event: Pick<RequestEvent, 'request' | 'getClientAddress'>,
	project: Pick<Project, 'id' | 'visibility' | 'member_role'>
) {
	const { method, headers } = event.request;
	const shown = project.visibility === 'public' || project.visibility === 'unlisted';
	if (!shown || project.member_role || method !== 'GET') return;
	// Nobody came: the browser fetched it ahead, or lib/poll.ts brings an open page up to date.
	if (headers.has('sec-purpose') || headers.has('x-refresh')) return;
	void fetch(`${ANALYTICS_URL}/v1/views`, {
		method: 'POST',
		body: JSON.stringify({ project_id: project.id }),
		headers: {
			authorization: `Bearer ${INGEST_TOKEN}`,
			'content-type': 'application/json',
			// Analytics hashes the address for the day and drops bots.
			'x-forwarded-for': event.getClientAddress(),
			'user-agent': headers.get('user-agent') ?? '',
			'cf-ipcountry': headers.get('cf-ipcountry') ?? ''
		},
		signal: AbortSignal.timeout(2000)
	}).catch((cause) => console.error('record view', cause));
}
