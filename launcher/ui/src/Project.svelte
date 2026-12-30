<script lang="ts">
	import Badge from '#web/lib/components/Badge.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { formatAgo, formatCount, formatDate, newestFirst, shorten } from '#web/lib/content.ts';
	import { untrack } from 'svelte';
	import { api, type At, type Instance, type Project, type Release, type Source } from './api.ts';
	import Loading from '#web/lib/components/Loading.svelte';
	import Face from './Face.svelte';
	import Keep from './Keep.svelte';
	import { instead } from './kit/pages.svelte.ts';
	import { add, installPack } from './install.ts';
	import { act, app, back, go, instanceOf, tags } from './state.svelte.ts';
	import Tabs from './Tabs.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { CONTENT, LOADERS, SITES, there, what } from './words.ts';
	let { source, id, sources, into }: { source: Source; id: string; sources?: At[]; into?: string } = $props();
	/** Where it is looked at now; the page may offer several. */
	let at = $state<At>(untrack(() => ({ source, id })));

	let project = $state<Project>();
	let releases = $state<Release[]>();
	let problem = $state('');
	let tab = $state<'about' | 'gallery' | 'versions'>('about');
	let target = $derived(into ? instanceOf(into) : undefined);
	let kind = $derived(project?.kind ?? 'mod');
	let waits = $derived(!!project && !!app.busy[`add ${project.id}`]);
	let has = $derived(target && project && there(target.items, project));

	const LINKS = [
		['source', 'Source code', 'code'],
		['issues', 'Report a problem', 'flag'],
		['wiki', 'Wiki', 'help'],
		['discord', 'Discord', 'people'],
		['donate', 'Donate', 'heart']
	] as const;
	/** Where it has to be installed, in words, or nothing where its site does not say. */
	const sides: Record<string, string> = {
		required: 'Needed',
		optional: 'Optional',
		unsupported: 'Not needed'
	};
	let games = $derived(
		newestFirst(
			project?.about.games.length ? project.about.games : [...new Set(releases?.flatMap((r) => r.games))]
		)
	);
	let loaders = $derived([
		...new Set(releases?.length ? releases.flatMap((r) => r.loaders) : (project?.loaders ?? []))
	]);
	let categories = $derived(
		(project?.categories ?? []).flatMap(
			(id) => tags.now.find((t) => t.kind === 'category' && t.id === id)?.name ?? []
		)
	);
	const loaderName = (l: string) => LOADERS[l as keyof typeof LOADERS] ?? l[0]?.toUpperCase() + l.slice(1);
	let looking = $state(false);
	let looked = $state(0);
	let picture = $derived(project?.about.gallery[looked]);
	const open = (url: string) => act('page', () => api.openPage({ url }));

	async function load() {
		problem = '';
		const mine = at;
		try {
			const found = await api.project(mine, (newer) => mine === at && (project = newer));
			// Another site was chosen meanwhile.
			if (mine !== at) return;
			project = found;
			releases = undefined;
			const all = await api.releases(
				{ source: mine.source, project: found.id },
				(newer) => mine === at && (releases = newer)
			);
			if (mine === at) releases = all;
		} catch (cause) {
			if (mine !== at) return;
			// Perhaps it is a draft, which its site shows to its team only.
			if (mine.source === 'modkitsu' && app.me) return instead(`/projects/${mine.id}`);
			problem = String(cause);
		}
	}
	$effect(() => {
		tags.load();
		void load();
	});

	type Notes = { changes: string; needs: { project?: Project; words: string }[] };
	let notes = $state<Record<string, Notes>>({});
	const why = (d: Release['needs'][number]) =>
		d.incompatible ? 'Does not work with it' : d.required ? 'Needed' : 'Optional';
	/** What changed in a version and what it needs, once somebody asks. */
	async function read(r: Release) {
		if (notes[r.id]) return;
		// Large, and only needed here. Without an address for them, its pictures become links.
		const { markdown } = await import('#web/lib/server/markdown.ts');
		notes[r.id] = { changes: markdown(r.changelog), needs: [] };
		// shortcut: the names of the first 12, ask for all at once if projects need more
		const needs = await Promise.all(
			r.needs.slice(0, 12).map(async (d) => ({
				project: await api.brief({ source: r.source, id: d.project }).catch(() => undefined),
				words: why(d)
			}))
		);
		notes[r.id]!.needs = needs;
	}

	/** Links leave through the browser. */
	function leave(e: MouseEvent) {
		const link = (e.target as Element).closest('a');
		if (!link) return;
		e.preventDefault();
		const url = link.getAttribute('href');
		if (url && project) open(new URL(url, project.page).href);
	}

	const fits = (r: Release, i: Instance) =>
		r.games.includes(i.game) &&
		(kind !== 'mod' ||
			r.loaders.includes(i.loader) ||
			(i.loader === 'forge' && !r.loaders.length) ||
			(i.loader === 'quilt' && r.loaders.includes('fabric')));
	let choosing = $state(false);
	let chosen = $state<Release>();
	let places = $derived(
		(app.instances ?? []).map((i) => ({
			instance: i,
			ok: chosen ? fits(chosen, i) : (releases ?? []).some((r) => fits(r, i))
		}))
	);
	/** Of what no instance holds only the file is of use. */
	let loose = $derived(kind === 'plugin' || kind === 'datapack');
	let verb = $derived(loose ? 'Download' : 'Install');
	function install(release?: Release) {
		if (!project) return;
		if (loose) return void save(release);
		if (kind === 'modpack') return void installPack(project, release);
		if (target) return void add(target, project, release);
		chosen = release;
		choosing = true;
	}
	const save = (release?: Release) =>
		act(`add ${project!.id}`, async () => {
			const newest = release ?? releases?.find((r) => r.channel === 'release') ?? releases?.[0];
			if (!newest) throw `${project!.title} has no version yet.`;
			const at = await api.saveRelease({ source: newest.source, release: newest.id });
			if (at) toast(`Saved as ${at}`);
		});
	let shown = $state(30);
	let list = $derived(target && !loose ? (releases ?? []).filter((r) => fits(r, target)) : (releases ?? []));
</script>

<div class="stack">
	{#if app.views.length > 1}
		<div>
			<button type="button" class="quiet" onclick={back}><Icon name="back" />Back</button>
		</div>
	{/if}
	{#if problem}
		<div class="panel row" role="alert">
			<p>This project could not be loaded. {problem}</p>
			<button type="button" onclick={load}>Try again</button>
		</div>
	{/if}
	{#if project}
		<header>
			<Face src={project.icon} icon={kind} size="big" />
			<div class="about">
				<h1>{project.title}</h1>
				{#if project.authors.length}<p class="muted">by {project.authors.join(', ')}</p>{/if}
				<p>{project.summary}</p>
				<p class="muted facts">
					<Badge>{CONTENT[kind].one}</Badge>
					{#if !sources?.[1]}<Badge>{SITES[at.source]}</Badge>{/if}
					<span><Icon name="download" />{formatCount(project.downloads)} downloads</span>
					{#if project.followers}
						<span><Icon name="heart" />{formatCount(project.followers)} followers</span>
					{/if}
					{#if project.updated}<span><Icon name="history" />Updated {formatAgo(project.updated)}</span>{/if}
				</p>
			</div>
			<div class="row">
				{#if has}<Badge tone="ok">In {target?.name}</Badge>
				{:else}
					<button type="button" class="primary" disabled={waits} onclick={() => install()}>
						<Icon name="download" />{#if waits}{verb}ing{:else if target && !loose}Add to {target.name}{:else}{verb}{/if}
					</button>
				{/if}
				{#if at.source === 'modkitsu'}
					{#key project.slug + app.me?.id}<Keep slug={project.slug} />{/key}
				{/if}
				<button type="button" onclick={() => open(project!.page)}>
					<Icon name="open" />Open page
				</button>
			</div>
		</header>
		{#if loose}
			<p class="panel">
				{kind === 'plugin'
					? 'A plugin is for a server. Download its file and put it into the plugins folder there.'
					: 'A data pack belongs to one world. Download its file and put it into the datapacks folder of the world.'}
			</p>
		{/if}
		{#if sources?.[1]}
			<div class="picks" role="group" aria-label="Get it from">
				{#each sources as one (one.source)}
					<label>
						<input
							type="radio"
							name="from"
							checked={at.source === one.source}
							onchange={() => (at = one)}
						/>{SITES[one.source]}
					</label>
				{/each}
			</div>
		{/if}
		<Tabs
			label="Parts of this project"
			bind:at={tab}
			tabs={[
				['about', 'About'],
				...(project.about.gallery.length
					? [['gallery', 'Gallery', project.about.gallery.length] as ['gallery', string, number]]
					: []),
				['versions', 'Versions', list.length]
			]}
		/>
		{#if tab === 'about'}
			<div class="desk">
				<!-- The links in it are links; this only sends them elsewhere. -->
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
				<div class="panel prose" onclick={leave} onauxclick={leave}>
					{#if project.html}
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- made safe by our site, see web/src/routes/launcher/about -->
						{@html project.html}
					{:else}<p class="muted">Its description cannot be shown right now. Its page has it.</p>{/if}
				</div>
				<aside class="panel" aria-label="Facts">
					{#if games.length}
						<section>
							<h2>Minecraft versions</h2>
							<p class="tags">
								{#each games.slice(0, 12) as game (game)}<span>{game}</span>{/each}
								{#if games.length > 12}<span>and {games.length - 12} more</span>{/if}
							</p>
						</section>
					{/if}
					{#if loaders.length && kind !== 'resourcepack'}
						<section>
							<h2>{kind === 'shader' ? 'Works with' : 'Loaders'}</h2>
							<p class="tags">
								{#each loaders as l (l)}<span>{loaderName(l)}</span>{/each}
							</p>
						</section>
					{/if}
					{#if categories.length}
						<section>
							<h2>Categories</h2>
							<p class="tags">
								{#each categories as name (name)}<span>{name}</span>{/each}
							</p>
						</section>
					{/if}
					{#if LINKS.some(([id]) => project!.about.links[id])}
						<section>
							<h2>Links</h2>
							{#each LINKS as [id, name, icon] (id)}
								{const url = $derived(project.about.links[id])}
								{#if url}
									<button type="button" class="quiet" title={url} onclick={() => open(url)}>
										<Icon name={icon} />{name}
									</button>
								{/if}
							{/each}
						</section>
					{/if}
					<section>
						<h2>Details</h2>
						<dl>
							{#if project.about.license}
								<dt>Licence</dt>
								<dd>
									{#if project.about.license_url}
										<a href={project.about.license_url} onclick={leave}>{project.about.license}</a>
									{:else}{project.about.license}{/if}
								</dd>
							{/if}
							{#if sides[project.about.client]}
								<dt>On your computer</dt>
								<dd>{sides[project.about.client]}</dd>
							{/if}
							{#if sides[project.about.server]}
								<dt>On the server</dt>
								<dd>{sides[project.about.server]}</dd>
							{/if}
							{#if project.about.published}
								<dt>Published</dt>
								<dd>{formatDate(project.about.published)}</dd>
							{/if}
							{#if project.updated}
								<dt>Updated</dt>
								<dd>{formatDate(project.updated)}</dd>
							{/if}
						</dl>
					</section>
				</aside>
			</div>
		{:else if tab === 'gallery'}
			<ul class="gallery">
				{#each project.about.gallery as image, n (image.url)}
					<li>
						<button type="button" onclick={() => ((looked = n), (looking = true))}>
							<img
								src={image.url}
								alt={image.title || `Image ${n + 1} of ${project.title}`}
								loading="lazy"
								decoding="async"
							/>
							{#if image.title}<span>{image.title}</span>{/if}
						</button>
					</li>
				{/each}
			</ul>
		{:else if list.length}
			<ul class="versions">
				{#each list.slice(0, shown) as r (r.id)}
					<li>
						<details ontoggle={(e) => e.currentTarget.open && read(r)}>
							<summary>
								<strong>{r.number}</strong>
								{#if r.channel !== 'release'}<Badge tone="warn">{r.channel}</Badge>{/if}
								<span class="muted">
									{shorten(newestFirst(r.games), 3)}{#if r.loaders.length && kind !== 'resourcepack'}, {r.loaders
											.map(loaderName)
											.join(', ')}{/if}
								</span>
								<span class="muted">{formatDate(r.published)}</span>
							</summary>
							{const more = $derived(notes[r.id])}
							{#if more}
								<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
								<div class="prose notes" onclick={leave} onauxclick={leave}>
									{#if more.changes.trim()}
										<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized by markdown() -->
										{@html more.changes}
									{:else}<p class="muted">Its makers did not write what changed.</p>{/if}
								</div>
								{#if r.needs.length}
									<div class="needs">
										<strong>Goes with</strong>
										{#each more.needs as need, n (n)}
											{const other = $derived(need.project)}
											{#if other}
												<button
													type="button"
													onclick={() =>
														go({
															page: 'project',
															source: other.source,
															id: other.id,
															...(into && { into })
														})}
												>
													<Face src={other.icon} size="small" /><span>
														{other.title}<small>{need.words}</small>
													</span>
												</button>
											{/if}
										{:else}<span class="muted" role="status">Loading…</span>{/each}
									</div>
								{/if}
							{/if}
						</details>
						{#if has?.release === r.id}<Badge tone="ok">Installed</Badge>
						{:else}
							<button
								type="button"
								disabled={waits}
								onclick={() => install(r)}
								aria-label="{verb} {r.number}"
							>
								{verb}
							</button>
						{/if}
					</li>
				{/each}
			</ul>
			{#if list.length > shown}
				<div><button type="button" onclick={() => (shown += 30)}>Show more</button></div>
			{/if}
		{:else if releases}
			<EmptyState title={target ? `No version for ${what(target)}` : 'No version yet'}>
				<p>
					{target
						? 'Try another version of Minecraft or another loader.'
						: 'Its makers have not published one.'}
				</p>
			</EmptyState>
		{/if}
	{:else if !problem}<Loading />{/if}
</div>

{#if project && picture}
	<div class="viewer">
		<Dialog bind:open={looking} title={picture.title || project.title}>
			<div class="stack">
				<img src={picture.url} alt={picture.title || `Image ${looked + 1} of ${project.title}`} />
				{#if picture.description}<p>{picture.description}</p>{/if}
				{#if project.about.gallery.length > 1}
					{const many = $derived(project.about.gallery.length)}
					<div class="row step">
						<button type="button" onclick={() => (looked = (looked + many - 1) % many)}>
							<Icon name="left" />Previous
						</button>
						<span class="muted">{looked + 1} of {many}</span>
						<button type="button" onclick={() => (looked = (looked + 1) % many)}>
							Next<Icon name="right" />
						</button>
					</div>
				{/if}
			</div>
		</Dialog>
	</div>
{/if}

{#if project}
	<div class="size">
		<Dialog bind:open={choosing} title="Install {project.title}{chosen ? ` ${chosen.number}` : ''} to">
			{#if places.length}
				<ul class="places">
					{#each places as { instance, ok } (instance.id)}
						{const has = $derived(project && there(instance.items, project))}
						<li>
							<button
								type="button"
								disabled={!ok || (!!has && !chosen)}
								onclick={() => {
									choosing = false;
									add(instance, project!, chosen);
								}}
							>
								<Face src={instance.picture || instance.icon} size="small" own />
								<span>
									<strong>{instance.name}</strong>
									<span class="muted">
										{what(instance)}{#if has && !chosen}, already there{:else if !ok}, does not fit{/if}
									</span>
								</span>
							</button>
						</li>
					{/each}
				</ul>
			{:else}<p>You have no instance yet. Make one on the Home page first.</p>{/if}
		</Dialog>
	</div>
{/if}

<style>
	.size {
		display: contents;
		--dialog: 30rem;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: start;
		gap: 1rem 1.25rem;
	}
	.about {
		display: grid;
		flex: 1 1 18rem;
		gap: 0.4rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.desk {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1rem;
	}
	@container (min-width: 46rem) {
		.desk {
			grid-template-columns: minmax(0, 1fr) 16rem;
		}
	}
	.prose.panel {
		font-size: 1rem;
	}
	aside,
	aside section {
		display: grid;
		gap: 0.5rem;
	}
	aside {
		gap: 1.25rem;
	}
	aside h2 {
		font-size: 1rem;
	}
	aside button {
		justify-content: start;
		min-height: 2.25rem;
		margin-inline: -0.6rem;
		padding-inline: 0.6rem;
	}
	.tags {
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem;
	}
	.tags span {
		padding: 0.15rem 0.5rem;
		border-radius: 0.45rem;
		background: var(--hover);
		font-size: var(--small);
	}
	dl {
		display: grid;
		gap: 0.5rem;
		margin: 0;
		font-size: var(--small);
	}
	dt {
		color: var(--ink-2);
	}
	dd {
		margin: -0.45rem 0 0;
		overflow-wrap: anywhere;
	}
	.gallery {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	.gallery button {
		display: grid;
		align-content: start;
		gap: 0;
		width: 100%;
		height: 100%;
		padding: 0;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		font-weight: 400;
		white-space: normal;
	}
	.gallery button:hover {
		border-color: var(--accent);
	}
	.gallery img {
		width: 100%;
		aspect-ratio: 16 / 9;
		object-fit: cover;
	}
	.gallery button > span {
		padding: 0.6rem 0.75rem;
		overflow-wrap: anywhere;
	}
	.viewer {
		display: contents;
		--dialog: 64rem;
	}
	.viewer img {
		width: 100%;
		max-height: 65vh;
		object-fit: contain;
	}
	.step {
		justify-content: space-between;
	}
	.facts > span {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.3rem 0.7rem;
		font-size: var(--small);
	}
	.versions,
	.places {
		padding: 0.35rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
	}
	.versions > li {
		display: flex;
		align-items: start;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.6rem 0.75rem;
	}
	.versions > li + li,
	.places > li + li {
		border-top: 1px solid var(--line);
	}
	details {
		flex: 1;
		min-width: 0;
	}
	summary {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.2rem 0.7rem;
		min-height: 2.35rem;
		overflow-wrap: anywhere;
		cursor: pointer;
	}
	summary::before {
		content: '';
		width: 0.45rem;
		height: 0.45rem;
		margin-inline: 0.15rem 0.1rem;
		border: solid var(--ink-2);
		border-width: 0 2px 2px 0;
		rotate: -45deg;
		transition: rotate 0.15s;
	}
	[open] > summary::before {
		rotate: 45deg;
	}
	.notes {
		padding-block: 0.5rem 0.75rem;
		font-size: 1rem;
	}
	.needs {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		padding-bottom: 0.5rem;
	}
	.needs button {
		gap: 0.6rem;
		padding: 0.35rem 0.75rem 0.35rem 0.35rem;
		text-align: start;
	}
	.needs button > span:last-child {
		display: grid;
	}
	small {
		color: var(--ink-2);
		font-weight: 400;
	}
	summary > .muted {
		font-size: var(--small);
	}
	.versions > li > button {
		min-height: 2.35rem;
	}
	.places button {
		justify-content: start;
		gap: 0.85rem;
		width: 100%;
		min-height: 3.75rem;
		padding: 0.5rem 0.75rem;
		border: 0;
		border-radius: 0.7rem;
		background: none;
		text-align: start;
		white-space: normal;
	}
	.places button:hover:enabled {
		background: var(--hover);
	}
	.places button > span:last-child {
		display: grid;
		font-size: var(--small);
		font-weight: 400;
	}
	strong {
		font-size: 1rem;
		font-weight: 500;
	}
</style>
