<script lang="ts">
	import Badge from '#web/lib/components/Badge.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { formatAgo, formatCount, formatDate, newestFirst, shorten } from '#web/lib/content.ts';
	import { untrack } from 'svelte';
	import { api, type At, type Instance, type Project, type Release, type Source } from './api.ts';
	import Face from './Face.svelte';
	import { add, installPack } from './install.ts';
	import { act, app, back, instanceOf } from './state.svelte.ts';
	import Tabs from './Tabs.svelte';
	import { CONTENT, LOADERS, SITES, there, what } from './words.ts';
	let { source, id, sources, into }: { source: Source; id: string; sources?: At[]; into?: string } = $props();
	/** Where it is looked at now; the page may offer several. */
	let at = $state<At>(untrack(() => ({ source, id })));

	let project = $state<Project>();
	let releases = $state<Release[]>();
	let html = $state('');
	let problem = $state('');
	let tab = $state<'about' | 'versions'>('about');
	let target = $derived(into ? instanceOf(into) : undefined);
	let kind = $derived(project?.kind ?? 'mod');
	let waits = $derived(!!project && !!app.busy[`add ${project.id}`]);
	let has = $derived(target && project && there(target.items, project));

	// The policy of the window shows pictures from these only; others become links.
	const ours = /^https:\/\/(cdn\.modrinth\.com|media\.forgecdn\.net|([\w-]+\.)*modkitsu\.my\.id)\//;

	async function load() {
		problem = '';
		const mine = at;
		try {
			const found = await api.project(mine);
			// Another site was chosen meanwhile.
			if (mine !== at) return;
			project = found;
			releases = undefined;
			// Large, and only needed here.
			const { markdown } = await import('#web/lib/server/markdown.ts');
			html = markdown(found.body, (url) => (ours.test(url) ? url : null));
			const all = await api.releases({ source: mine.source, project: found.id });
			if (mine === at) releases = all;
		} catch (cause) {
			if (mine === at) problem = String(cause);
		}
	}
	$effect(() => void load());

	/** Links leave through the browser. */
	function leave(e: MouseEvent) {
		const link = (e.target as Element).closest('a');
		if (!link) return;
		e.preventDefault();
		const url = link.getAttribute('href');
		if (url && project) act('page', () => api.openPage({ url: new URL(url, project!.page).href }));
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
	function install(release?: Release) {
		if (!project) return;
		if (kind === 'modpack') return void installPack(project, release);
		if (target) return void add(target, project, release);
		chosen = release;
		choosing = true;
	}
	let shown = $state(30);
	let list = $derived(target ? (releases ?? []).filter((r) => fits(r, target)) : (releases ?? []));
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
				<p>{project.summary}</p>
				<p class="muted facts">
					<Badge>{CONTENT[kind].one}</Badge>
					{#if !sources?.[1]}<Badge>{SITES[at.source]}</Badge>{/if}
					<span>{formatCount(project.downloads)} downloads</span>
					{#if project.updated}<span>Updated {formatAgo(project.updated)}</span>{/if}
				</p>
			</div>
			<div class="row">
				{#if has}<Badge tone="ok">In {target?.name}</Badge>
				{:else}
					<button type="button" class="primary" disabled={waits} onclick={() => install()}>
						<Icon name="download" />{#if waits}Installing{:else if target}Add to {target.name}{:else}Install{/if}
					</button>
				{/if}
				<button type="button" onclick={() => act('page', () => api.openPage({ url: project!.page }))}>
					<Icon name="open" />Open page
				</button>
			</div>
		</header>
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
				['versions', 'Versions', list.length]
			]}
		/>
		{#if tab === 'about'}
			<!-- The links in it are links; this only sends them elsewhere. -->
			<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
			<div class="panel prose" onclick={leave} onauxclick={leave}>
				<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized by markdown() -->
				{@html html}
			</div>
		{:else if list.length}
			<ul>
				{#each list.slice(0, shown) as r (r.id)}
					<li>
						<div>
							<strong>{r.number}</strong>
							{#if r.channel !== 'release'}<Badge tone="warn">{r.channel}</Badge>{/if}
							<span class="muted">
								{shorten(newestFirst(r.games), 3)}{#if r.loaders.length && kind !== 'resourcepack'}, {r.loaders
										.map((l) => LOADERS[l as keyof typeof LOADERS] ?? l)
										.join(', ')}{/if}
							</span>
							<span class="muted">{formatDate(r.published)}</span>
						</div>
						{#if has?.release === r.id}<Badge tone="ok">Installed</Badge>
						{:else}
							<button
								type="button"
								disabled={waits}
								onclick={() => install(r)}
								aria-label="Install {r.number}"
							>
								Install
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
	{:else if !problem}<p class="panel" role="status">Loading…</p>{/if}
</div>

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
								<Face src={instance.icon} size="small" />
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
	.facts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.3rem 0.7rem;
		font-size: var(--small);
	}
	ul {
		padding: 0.35rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
	}
	li:not(.places li) {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.6rem 0.75rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li > div {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.2rem 0.7rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	li > div > .muted {
		font-size: var(--small);
	}
	li > button {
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
