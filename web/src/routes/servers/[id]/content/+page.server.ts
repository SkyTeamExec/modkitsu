import type { components } from '#lib/api/schema.d.ts';
import { TAKES, type ProjectType } from '#lib/content.ts';
import { api } from '#lib/server/api.ts';
import { ok } from '#lib/server/fleet.ts';
import { picture, remote } from '#lib/server/images.ts';
import type { Card } from '#lib/shapes.ts';

type Source = components['schemas']['contentSource'];
const said = (error: unknown) => (error as { detail?: string } | undefined)?.detail;
const iconOf = (source: string, icon: string) => (source === 'modkitsu' ? picture : remote)(icon, 'icon');

export async function load(event) {
	const { server } = await event.parent();
	const path = { id: event.params.id };
	const query = event.url.searchParams;
	const takes = TAKES[server.loader];
	if (!takes) return { takes: null };
	const q = query.get('q') ?? '';
	const source = (query.get('source') ?? '') as Source | '';
	const at = Math.max(1, Math.trunc(Number(query.get('page'))) || 1);
	const finding = query.has('find');
	// A node that is away is said on the page, not as an error page.
	const [installed, newer, sharing, found] = await Promise.all([
		api(event).GET('/v1/servers/{id}/content', { params: { path } }),
		finding ? undefined : api(event).GET('/v1/servers/{id}/content/updates', { params: { path } }),
		// Only a game with mods has scripts and settings of its own to give.
		finding || takes.type !== 'mod'
			? undefined
			: api(event).GET('/v1/servers/{id}/client-files', { params: { path } }),
		finding
			? ok(
					api(event).GET('/v1/content/search', {
						params: {
							query: {
								...{
									type: takes.type,
									q,
									page: at,
									game_version: server.game_version,
									loader: takes.loaders
								},
								...(source && { source })
							}
						}
					})
				)
			: undefined
	]);
	return {
		takes: takes.type,
		shares: sharing?.data?.on,
		finding,
		q,
		source,
		at,
		installed: (installed.data?.items ?? []).map((i) => ({
			...i,
			id: `${i.client_only ? 'players' : 'server'}/${i.file}`,
			picture: i.source && i.icon ? iconOf(i.source, i.icon) : null,
			update: newer?.data?.items.find((u) => u.source === i.source && u.project_id === i.project_id)
		})),
		problem: installed.data ? '' : (said(installed.error) ?? 'The list could not be read.'),
		/** The list itself is there; only whether there is something newer is not known. */
		unchecked: !!installed.data && !!newer && !newer.data,
		found: found?.items.map((p) => {
			const first = p.sources[0]!;
			return {
				...{ id: p.id, slug: p.slug, title: p.title, summary: p.summary, downloads: p.downloads },
				...{ updated_at: p.updated_at, loaders: [], categories: p.categories, scene: null },
				type: p.type as ProjectType,
				picture: iconOf(first.source, p.icon),
				sources: p.sources,
				href:
					first.source === 'modkitsu'
						? `/projects/${p.slug}`
						: first.source === 'modrinth'
							? `https://modrinth.com/project/${first.id}`
							: `https://www.curseforge.com/projects/${first.id}`,
				...(p.authors[0] && { by: { name: p.authors[0], href: '' } })
			} satisfies Card & Record<string, unknown>;
		}),
		more: found?.more ?? false,
		away: found?.away ?? []
	};
}
