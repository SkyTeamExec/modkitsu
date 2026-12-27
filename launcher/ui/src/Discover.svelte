<script lang="ts" module>
	import type { Kind, Project, Query, Source } from './api.ts';
	import type { View } from './state.svelte.ts';
	type Seen = {
		query: Omit<Query, 'page'>;
		items: Project[];
		more: boolean;
		page: number;
	};
	/** Whoever comes back from a project finds the search as they left it. */
	const seen = new WeakMap<View, Seen>();
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import Badge from '#web/lib/components/Badge.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Few from '#web/lib/components/Few.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import Select from '#web/lib/components/Select.svelte';
	import { formatAgo, formatCount, newestFirst } from '#web/lib/content.ts';
	import { api } from './api.ts';
	import Face from './Face.svelte';
	import { add, installPack } from './install.ts';
	import { app, back, go, instanceOf, tags } from './state.svelte.ts';
	import { CONTENT, filters, join, LOADERS, SITES, there, what } from './words.ts';
	let { view }: { view: View & { page: 'discover' } } = $props();

	const from = untrack(() => view);
	const { into } = from;
	const before = seen.get(from);
	let query = $state<Omit<Query, 'page'>>(
		before?.query ?? {
			words: '',
			source: (localStorage.getItem('source') as Source | null) || null,
			kind: from.kind ?? 'mod',
			game: null,
			loaders: [],
			categories: [],
			sort: 'relevance'
		}
	);
	let target = $derived(into ? instanceOf(into) : undefined);
	let kinds = $derived(
		(Object.keys(CONTENT) as Kind[]).filter(
			(k) => !target || (k !== 'modpack' && (k !== 'mod' || target.loader !== 'vanilla'))
		)
	);
	// Modpacks of CurseForge have a form of their own.
	let sites = $derived(
		(Object.keys(SITES) as Source[]).filter((s) => query.kind !== 'modpack' || s !== 'curseforge')
	);
	let source = $derived(query.source && sites.includes(query.source) ? query.source : null);
	// Packs and shaders fit any loader.
	let loads = $derived(query.kind === 'mod' || query.kind === 'modpack');

	let all = $derived(tags.now);
	let games = $derived(newestFirst(all.filter((t) => t.kind === 'game_version').map((t) => t.id)));
	let groups = $derived(filters(all, query.kind));
	const nameOf = (id: string) => all.find((t) => t.kind === 'category' && t.id === id)?.name;

	let items = $state<Project[]>(before?.items ?? []);
	let more = $state(before?.more ?? false);
	let page = $state(before?.page ?? 1);
	let waiting = $state(!before);
	let away = $state<Source[]>([]);
	let failed = $state(false);
	let run = 0;
	$effect(() => () => {
		if (items.length) seen.set(from, { query: $state.snapshot(query), items, more, page });
	});

	async function look(next: number) {
		const mine = ++run;
		waiting = true;
		const asked: Query = {
			...$state.snapshot(query),
			words: query.words.trim(),
			source,
			game: target?.game ?? query.game,
			loaders: !loads
				? []
				: target
					? target.loader === 'vanilla'
						? []
						: [target.loader]
					: $state.snapshot(query.loaders),
			page: next
		};
		const found = await api.search({ query: asked }).catch(() => null);
		// Somebody typed on meanwhile.
		if (mine !== run) return;
		waiting = false;
		failed = !found;
		away = found?.away ?? [];
		if (!found) return;
		items = join(next === 1 ? [] : items, found.items);
		more = found.more;
		page = next;
	}
	let timer: ReturnType<typeof setTimeout>;
	function type() {
		clearTimeout(timer);
		timer = setTimeout(() => look(1), 300);
	}
	const again = () => {
		clearTimeout(timer);
		look(1);
	};
	$effect(() => {
		tags.load();
		if (!before) untrack(again);
		return () => clearTimeout(timer);
	});

	function choose(change: Partial<Query>) {
		// A category of mods means nothing for shaders.
		if (change.kind && change.kind !== query.kind) change = { ...change, categories: [], loaders: [] };
		Object.assign(query, change);
		if ('source' in change) localStorage.setItem('source', change.source ?? '');
		again();
	}
	const toggle = (list: string[], id: string) =>
		list.includes(id) ? list.filter((other) => other !== id) : [...list, id];

	/** What is on, each with the way to take it off. */
	let on = $derived([
		...(target || !query.game
			? []
			: [{ id: 'game', name: `Minecraft ${query.game}`, off: () => choose({ game: null }) }]),
		...(target || !loads ? [] : query.loaders).map((id) => ({
			id,
			name: LOADERS[id as keyof typeof LOADERS],
			off: () => choose({ loaders: toggle(query.loaders, id) })
		})),
		...query.categories.map((id) => ({
			id,
			name: nameOf(id) ?? id,
			off: () => choose({ categories: toggle(query.categories, id) })
		}))
	]);
	const clear = () => choose({ game: null, loaders: [], categories: [] });
	let open = $state(false);

	const has = (p: Project) => target && there(target.items, p);
</script>

<div class="stack">
	<header>
		{#if target}
			<button type="button" class="quiet" aria-label="Back to {target.name}" onclick={back}>
				<Icon name="back" />
			</button>
		{/if}
		<div>
			<h1>{target ? `Add to ${target.name}` : 'Discover'}</h1>
			{#if target}<p class="muted">Only what fits {what(target)}.</p>{/if}
		</div>
	</header>
	<div class="picks" role="group" aria-label="Kind">
		{#each kinds as value (value)}
			<label>
				<input
					type="radio"
					name="kind"
					{value}
					checked={query.kind === value}
					onchange={() => choose({ kind: value })}
				/><Icon name={value} />{CONTENT[value].many}
			</label>
		{/each}
	</div>
	<form
		class="bar"
		onsubmit={(e) => {
			e.preventDefault();
			again();
		}}
	>
		<input
			type="search"
			bind:value={query.words}
			oninput={type}
			aria-label="Search {CONTENT[query.kind].many.toLowerCase()}"
			placeholder="Search {CONTENT[query.kind].many.toLowerCase()}"
		/>
		<div
			class="sort"
			onchange={(e) => choose({ sort: (e.target as HTMLSelectElement).value as Query['sort'] })}
		>
			<Select
				name="sort"
				label="Sort by"
				value={query.sort}
				options={[
					{ value: 'relevance', label: 'Best match' },
					{ value: 'downloads', label: 'Most downloads' },
					{ value: 'updated', label: 'Updated last' }
				]}
			/>
		</div>
		<button type="button" class="filters" aria-expanded={open} onclick={() => (open = !open)}>
			<Icon name="settings" />Filters{#if on.length}&nbsp;({on.length}){/if}
		</button>
	</form>
	<div class="desk">
		<aside aria-label="Filters" class={{ open }}>
			<fieldset>
				<legend>From</legend>
				<div class="picks">
					{#each [null, ...sites] as value (value)}
						<label>
							<input
								type="radio"
								name="source"
								checked={source === value}
								onchange={() => choose({ source: value })}
							/>{value ? SITES[value] : 'Everywhere'}
						</label>
					{/each}
				</div>
			</fieldset>
			{#if !target}
				<div class="field" onchange={(e) => choose({ game: (e.target as HTMLSelectElement).value || null })}>
					<strong>Minecraft version</strong>
					{#key games}
						<Select
							name="game"
							label="Minecraft version"
							value={query.game ?? ''}
							options={[{ value: '', label: 'Any version' }, ...games.map((g) => ({ value: g, label: g }))]}
						/>
					{/key}
				</div>
				{#if loads}
					<fieldset>
						<legend>Loader</legend>
						<div class="picks">
							{#each Object.entries(LOADERS).filter(([id]) => id !== 'vanilla') as [id, name] (id)}
								<label>
									<input
										type="checkbox"
										checked={query.loaders.includes(id)}
										onchange={() => choose({ loaders: toggle(query.loaders, id) })}
									/>{name}
								</label>
							{/each}
						</div>
					</fieldset>
				{/if}
			{/if}
			{#each groups as [heading, choices] (query.kind + heading)}
				<fieldset>
					<legend>{heading}</legend>
					<Few items={choices} keep={9} label={heading} key={(t) => t.id}>
						{#snippet each(t)}
							<span class="picks">
								<label>
									<input
										type="checkbox"
										checked={query.categories.includes(t.id)}
										disabled={query.categories.length >= 5 && !query.categories.includes(t.id)}
										onchange={() => choose({ categories: toggle(query.categories, t.id) })}
									/>{t.name}
								</label>
							</span>
						{/snippet}
					</Few>
				</fieldset>
			{/each}
		</aside>
		<section class="stack" aria-label="Results">
			{#if on.length}
				<div class="on" role="group" aria-label="Chosen filters">
					{#each on as one (one.id)}
						<button type="button" aria-label="Remove {one.name}" onclick={one.off}>
							{one.name}<Icon name="close" />
						</button>
					{/each}
					<button type="button" class="quiet" onclick={clear}>Clear all</button>
				</div>
			{/if}
			{#if failed}
				<div class="panel row" role="alert">
					<p>The search cannot be reached. Check your connection.</p>
					<button type="button" onclick={again}>Try again</button>
				</div>
			{:else if away.length}
				<p class="muted away" role="status">
					Without {away.map((s) => SITES[s]).join(' and ')}, which {away.length > 1 ? 'do' : 'does'} not answer
					right now.
				</p>
			{/if}
			{#if items.length}
				<ul aria-busy={waiting}>
					{#each items as p (`${p.source}/${p.id}`)}
						{const named = $derived(p.categories.map(nameOf).filter(Boolean))}
						<li>
							<button
								type="button"
								class="open"
								onclick={() =>
									go({
										page: 'project',
										source: p.source,
										id: p.id,
										sources: p.sources,
										...(into && { into })
									})}
							>
								<Face src={p.icon} icon={p.kind ?? query.kind} size="large" />
								<span>
									<span class="title">
										<strong>{p.title}</strong>
										{#if p.authors.length}<span class="muted">by {p.authors.join(', ')}</span>{/if}
									</span>
									<span class="summary">{p.summary}</span>
									{#if named.length}
										<span class="tags">
											{#each named.slice(0, 4) as name (name)}<span>{name}</span>{/each}
											{#if named.length > 4}<span>+{named.length - 4}</span>{/if}
										</span>
									{/if}
									<span class="muted facts">
										<span><Icon name="download" />{formatCount(p.downloads)}<i>downloads</i></span>
										{#if p.followers}
											<span><Icon name="heart" />{formatCount(p.followers)}<i>followers</i></span>
										{/if}
										{#if p.updated}<span><Icon name="history" />{formatAgo(p.updated)}</span>{/if}
										{#each p.sources as at (at.source)}<Badge>{SITES[at.source]}</Badge>{/each}
									</span>
								</span>
							</button>
							{#if has(p)}<Badge tone="ok">Added</Badge>
							{:else if target}
								<button
									type="button"
									disabled={!!app.busy[`add ${p.id}`]}
									onclick={() => add(target, p)}
									aria-label="Add {p.title}"
								>
									{app.busy[`add ${p.id}`] ? 'Adding' : 'Add'}
								</button>
							{:else if query.kind === 'modpack'}
								<button
									type="button"
									disabled={!!app.busy[`add ${p.id}`]}
									onclick={() => installPack(p)}
									aria-label="Install {p.title}"
								>
									{app.busy[`add ${p.id}`] ? 'Installing' : 'Install'}
								</button>
							{/if}
						</li>
					{/each}
				</ul>
				{#if more}
					<div class="more">
						<button type="button" disabled={waiting} onclick={() => look(page + 1)}>
							{waiting ? 'Loading' : 'Show more'}
						</button>
					</div>
				{/if}
			{:else if waiting}<p class="panel" role="status">Searching…</p>
			{:else if !failed}
				<EmptyState title="Nothing found">
					<p>
						{#if on.length}Nothing has all the filters you chose. Take one off.
						{:else if source === 'modkitsu'}ModKitsu has nothing like this yet. Other sites may have it.
						{:else}Try fewer or other words.{/if}
					</p>
					{#if on.length}<button type="button" onclick={clear}>Clear all filters</button>
					{:else if source === 'modkitsu'}
						<button type="button" onclick={() => choose({ source: null })}>Search everywhere</button>
					{/if}
				</EmptyState>
			{/if}
		</section>
	</div>
</div>

<style>
	header {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.desk {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1rem;
	}
	aside {
		display: none;
		gap: 1.25rem;
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
	}
	aside.open {
		display: grid;
	}
	@container (min-width: 46rem) {
		.desk {
			grid-template-columns: 15rem minmax(0, 1fr);
		}
		aside {
			display: grid;
		}
	}
	@container (min-width: 46rem) {
		.filters {
			display: none;
		}
	}
	fieldset,
	.field {
		display: grid;
		gap: 0.5rem;
		min-width: 0;
	}
	legend,
	.field > strong {
		margin-bottom: 0.5rem;
		font-weight: 600;
	}
	.field > strong {
		margin: 0;
	}
	aside .picks label {
		min-height: 2.1rem;
		padding-inline: 0.65rem;
		font-size: var(--small);
	}
	aside .picks label:has(:disabled) {
		opacity: 0.5;
		cursor: default;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem;
	}
	.bar input[type='search'] {
		flex: 1 1 14rem;
	}
	.sort {
		flex: 0 1 12rem;
	}
	/* The sky is behind them. */
	.picks label:not(:hover, :has(:checked)) {
		background: var(--surface);
	}
	.on {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	.on button {
		min-height: 2.1rem;
		padding-inline: 0.7rem;
		font-size: var(--small);
	}
	ul {
		display: grid;
		gap: 0.75rem;
		padding: 0;
		list-style: none;
		transition: opacity 0.2s;
	}
	[aria-busy='true'] {
		opacity: 0.6;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
	}
	li > :global(:not(.open)) {
		margin-inline-end: 1rem;
	}
	li > button:not(.open) {
		min-height: 2.35rem;
	}
	li > .open {
		flex: 1;
		align-items: start;
		justify-content: start;
		gap: 1rem;
		min-width: 0;
		padding: 1rem;
		border: 0;
		border-radius: calc(var(--radius-lg) - 1px);
		background: none;
		font-weight: 400;
		text-align: start;
		white-space: normal;
	}
	li > .open:hover {
		background: var(--hover);
	}
	.open > span:last-child {
		display: grid;
		gap: 0.35rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.title {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 0 0.5rem;
	}
	strong {
		font-weight: 600;
	}
	.title strong {
		font-size: 1.0625rem;
	}
	.title .muted {
		font-size: var(--small);
	}
	.summary {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
	}
	.tags {
		display: flex;
		flex-wrap: wrap;
		gap: 0.3rem;
	}
	.tags > span {
		padding: 0.1rem 0.5rem;
		border-radius: 0.45rem;
		background: var(--hover);
		font-size: 0.8125rem;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.9rem;
		font-size: var(--small);
	}
	.facts > span {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
	}
	i {
		font-style: normal;
	}
	.away {
		font-size: var(--small);
	}
	.more {
		display: grid;
		justify-content: center;
	}
</style>
