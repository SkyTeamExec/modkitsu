<script lang="ts" module>
	import type { Kind, Project, Query, Source } from './api.ts';
	import type { View } from './state.svelte.ts';
	type Seen = {
		query: Omit<Query, 'page' | 'after'>;
		items: Project[];
		more: boolean;
		page: number;
		after: string;
	};
	/** Whoever comes back from a project finds the search as they left it. */
	const seen = new WeakMap<View, Seen>();
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import Badge from '#web/lib/components/Badge.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Facet from '#web/lib/components/Facet.svelte';
	import Field from '#web/lib/components/Field.svelte';
	import Loading from '#web/lib/components/Loading.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import ProjectList from '#web/lib/components/ProjectList.svelte';
	import Select from '#web/lib/components/Select.svelte';
	import Types from '#web/lib/components/Types.svelte';
	import type { Card } from '#web/lib/shapes.ts';
	import { newestFirst } from '#web/lib/content.ts';
	import { category, categoryName, loader } from '#web/lib/tags.ts';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api } from './api.ts';
	import { iconAt } from './kit/images.ts';
	import { add, installPack } from './install.ts';
	import { app, back, go, instanceOf, tags } from './state.svelte.ts';
	import { CONTENT, filters, HELD, join, SITES, there, what } from './words.ts';
	let { view }: { view: View & { page: 'discover' } } = $props();

	const from = untrack(() => view);
	const { into } = from;
	const before = seen.get(from);
	let query = $state<Omit<Query, 'page' | 'after'>>(
		before?.query ?? {
			words: from.words ?? '',
			source: (localStorage.getItem('source') as Source | null) || null,
			kind: from.kind ?? (from.into ? 'mod' : null),
			game: null,
			loaders: [],
			categories: [],
			sort: 'relevance'
		}
	);
	let target = $derived(into ? instanceOf(into) : undefined);
	/** An empty one stands for everything. */
	let kinds = $derived(
		target ? HELD.filter((k) => k !== 'mod' || target.loader !== 'vanilla') : ['', ...Object.keys(CONTENT)]
	);
	let title = $derived(query.kind ? CONTENT[query.kind].many : 'Everything');
	// Modpacks of CurseForge have a form of their own.
	let sites = $derived(
		(Object.keys(SITES) as Source[]).filter((s) => query.kind !== 'modpack' || s !== 'curseforge')
	);
	let source = $derived(query.source && sites.includes(query.source) ? query.source : null);

	let all = $derived(tags.now);
	let loads = $derived(
		all.filter((t) => t.kind === 'loader' && (!query.kind || t.types.includes(query.kind)))
	);
	let games = $derived(newestFirst(all.filter((t) => t.kind === 'game_version').map((t) => t.id)));
	let groups = $derived(filters(all, query.kind));

	let items = $state<Project[]>(before?.items ?? []);
	let more = $state(before?.more ?? false);
	let page = $state(before?.page ?? 1);
	let after = before?.after ?? '';
	let waiting = $state(!before);
	let away = $state<Source[]>([]);
	let failed = $state('');
	let run = 0;
	$effect(() => () => {
		if (items.length) seen.set(from, { query: $state.snapshot(query), items, more, page, after });
	});

	async function look(next: number) {
		const mine = ++run;
		waiting = true;
		const asked: Query = {
			...$state.snapshot(query),
			words: query.words.trim(),
			source,
			game: target?.game ?? query.game,
			// Packs and shaders fit any loader.
			loaders: !target
				? $state.snapshot(query.loaders)
				: query.kind === 'mod' && target.loader !== 'vanilla'
					? [target.loader]
					: [],
			page: next,
			after: next === 1 ? '' : after
		};
		let problem = '';
		// A newer answer to what was shown from before takes its place, unless more was loaded under it.
		const found = await api
			.search({ query: asked }, (newer) => {
				if (mine !== run || next !== 1) return;
				items = newer.items;
				more = newer.more;
				after = newer.next;
				away = newer.away;
			})
			.catch((cause) => void (problem = String(cause)));
		// Somebody typed on meanwhile.
		if (mine !== run) return;
		waiting = false;
		failed = problem;
		away = found?.away ?? [];
		if (!found) return;
		items = join(next === 1 ? [] : items, found.items);
		more = found.more;
		after = found.next;
		page = next;
		// The next part is kept ready (`remember`), so that whoever scrolls does not wait for the sites.
		if (more) api.search({ query: { ...asked, page: next + 1, after } }).catch(() => {});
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
		if ('kind' in change && change.kind !== query.kind) change = { ...change, categories: [], loaders: [] };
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
		...(target ? [] : query.loaders).map((id) => ({
			id,
			name: loader(id)?.name ?? id,
			off: () => choose({ loaders: toggle(query.loaders, id) })
		})),
		...query.categories.map((id) => ({
			id,
			name: categoryName(id),
			off: () => choose({ categories: toggle(query.categories, id) })
		}))
	]);
	const clear = () => choose({ game: null, loaders: [], categories: [] });
	let open = $state(false);

	const SHAPES = [
		['grid', 'Grid'],
		['list', 'List']
	] as const;
	let shape = $state(localStorage.getItem('shape') === 'list' ? 'list' : 'grid');

	/** A box of the shared filters was ticked. */
	function tick(e: Event) {
		const box = e.target as HTMLInputElement;
		if (box.name === 'sort') return choose({ sort: box.value as Query['sort'] });
		if (box.name === 'game') return choose({ game: box.checked ? box.value : null });
		if (box.name === 'loader') return choose({ loaders: toggle(query.loaders, box.value) });
		if (box.name !== 'category') return;
		if (box.checked && query.categories.length >= 5) {
			box.checked = false;
			return toast('Up to five categories at once');
		}
		choose({ categories: toggle(query.categories, box.value) });
	}
	/** The shared parts are made of links; here they only say what is meant, such as #kind/shader. */
	function follow(e: MouseEvent) {
		const [, what = '', id = ''] =
			/^#(\w+)\/?(.*)$/.exec((e.target as Element).closest('a')?.getAttribute('href') ?? '') ?? [];
		if (!what) return;
		e.preventDefault();
		if (what === 'kind') choose({ kind: (id as Kind) || null });
		else if (what === 'game') choose({ game: null });
		else if (what === 'loader') choose({ loaders: [] });
		else if (what === 'category') {
			const gone = groups[Number(id)]?.[1].map((t) => t.id) ?? [];
			choose({ categories: query.categories.filter((c) => !gone.includes(c)) });
		} else {
			const p = items.find((one) => name(one) === id);
			if (!p) return;
			const { source, sources } = p;
			go({ page: 'project', source, id: p.id, sources, ...(into && { into }) });
		}
	}

	const name = (p: Project) => `${p.source}/${p.id}`;
	let cards = $derived(
		items.map((p): Card => ({
			...{
				id: name(p),
				slug: p.slug,
				type: p.kind ?? query.kind ?? 'mod',
				title: p.title,
				summary: p.summary
			},
			...{ downloads: p.downloads, updated_at: p.updated, scene: null },
			// Sites have some that we do not know by name.
			loaders: p.loaders.filter((id) => loader(id)),
			categories: p.categories.filter((id) => category(id)),
			followers: p.followers || undefined,
			picture: p.icon ? iconAt(p.icon) : null,
			by: p.authors.length ? { name: p.authors.join(', '), href: '' } : undefined
		}))
	);
	const has = (p: Project) => target && there(target.items, p);

	/** Goes on before the end comes into view. */
	function reach(end: HTMLElement) {
		const watch = new IntersectionObserver(
			([entry]) => {
				if (entry!.isIntersecting && !waiting && !failed) void look(page + 1);
			},
			{ root: end.closest('main'), rootMargin: '0px 0px 1200px' }
		);
		watch.observe(end);
		return () => watch.disconnect();
	}
</script>

{#snippet action(card: Card)}
	{const p = $derived(items.find((one) => name(one) === card.id))}
	{#if p}
		<div class="do">
			<span class="sites">
				{#each p.sources as at (at.source)}<Badge>{SITES[at.source]}</Badge>{/each}
			</span>
			{#if has(p)}<Badge tone="ok">Added</Badge>
			{:else if target}
				<button type="button" disabled={!!app.busy[`add ${p.id}`]} onclick={() => add(target, p)}>
					{app.busy[`add ${p.id}`] ? 'Adding' : 'Add'}<span class="visually-hidden"> {p.title}</span>
				</button>
			{:else if p.kind === 'modpack'}
				<button type="button" disabled={!!app.busy[`add ${p.id}`]} onclick={() => installPack(p)}>
					{app.busy[`add ${p.id}`] ? 'Installing' : 'Install'}<span class="visually-hidden"> {p.title}</span>
				</button>
			{/if}
		</div>
	{/if}
{/snippet}

<!-- What is clicked are links, which the keyboard reaches too. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="page" onclick={follow}>
	<header>
		{#if target}
			<button type="button" class="quiet" aria-label="Back to {target.name}" onclick={back}>
				<Icon name="back" />
			</button>
		{/if}
		<div>
			<h1>{target ? `Add to ${target.name}` : title}</h1>
			{#if target}<p class="muted">Only what fits {what(target)}.</p>{/if}
		</div>
	</header>

	<form
		role="search"
		class="panel top"
		onsubmit={(e) => {
			e.preventDefault();
			again();
		}}
	>
		<Types type={query.kind ?? ''} only={kinds} href={(kind) => `#kind/${kind}`} />
		<div class="query">
			<Icon name="search" />
			<input
				type="search"
				bind:value={query.words}
				oninput={type}
				maxlength="200"
				aria-label="Search {title.toLowerCase()}"
				placeholder="Name or purpose"
			/>
			<button class="primary">Search</button>
			<div class="shapes" role="radiogroup" aria-label="Show results as">
				{#each SHAPES as [value, name] (value)}
					<label data-tip={name}>
						<input
							type="radio"
							name="shape"
							class="visually-hidden"
							{value}
							bind:group={shape}
							onchange={() => localStorage.setItem('shape', value)}
						/><Icon name={value} /><span class="visually-hidden">{name}</span>
					</label>
				{/each}
			</div>
		</div>
		<button
			type="button"
			class="toggle"
			aria-expanded={open}
			aria-controls="filters"
			onclick={() => (open = !open)}
		>
			Filters{on.length ? ` (${on.length})` : ''}<Icon name="down" />
		</button>
	</form>

	<div class={['panel', 'filters', { open }]} id="filters" onchange={tick}>
		<Field label="Sort by">
			{#snippet control(attrs)}
				<Select
					name="sort"
					label="Sort by"
					value={query.sort}
					options={[
						{ value: 'relevance', label: 'Relevance' },
						{ value: 'downloads', label: 'Most downloads' },
						{ value: 'updated', label: 'Recently updated' }
					]}
					{...attrs}
				/>
			{/snippet}
		</Field>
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
			<Facet
				name="game"
				legend="Minecraft version"
				options={games.map((id) => ({ id, name: id }))}
				on={query.game ? [query.game] : []}
				wide
				clear="#game"
			/>
			{#if loads.length}
				<Facet
					name="loader"
					legend="Loader"
					options={loads.map((t) => ({ id: t.id, name: t.name, svg: t.icon }))}
					on={query.loaders}
					clear="#loader"
				/>
			{/if}
		{/if}
		{#each groups as [heading, choices], n (query.kind + heading)}
			<Facet
				name="category"
				legend={heading}
				options={choices.map((t) => ({ id: t.id, name: t.name, svg: t.icon }))}
				on={query.categories}
				clear="#category/{n}"
			/>
		{/each}
	</div>

	<section class="results stack" aria-label="Results">
		<h2 class="visually-hidden">Results</h2>
		{#if on.length}
			<div class="on" role="group" aria-label="Chosen filters">
				{#each on as one (one.id)}
					<button type="button" onclick={one.off}>
						<span class="visually-hidden">Remove </span>{one.name}<Icon name="close" />
					</button>
				{/each}
				{#if on.length > 1}<button type="button" class="quiet" onclick={clear}>Clear all</button>{/if}
			</div>
		{/if}
		{#if failed}
			<div class="panel row" role="alert">
				<p>{failed}</p>
				<button type="button" onclick={again}>Try again</button>
			</div>
		{:else if away.length}
			<p class="muted away" role="status">
				Without {away.map((s) => SITES[s]).join(' and ')}, which {away.length > 1 ? 'do' : 'does'} not answer right
				now.
			</p>
		{/if}
		{#if items.length}
			<div class="list" aria-busy={waiting}>
				<ProjectList
					items={cards}
					cards={shape === 'grid'}
					{action}
					lead={(card) => ({ href: `#project/${card.id}` })}
				/>
			</div>
			{#if more}
				<!-- Watched anew for every part: a short one may leave the end in view. -->
				{#key items.length}<div class="end" {@attach reach}></div>{/key}
				<button type="button" class="more" disabled={waiting} onclick={() => look(page + 1)}>
					{waiting ? 'Loading more' : 'Load more'}
				</button>
			{/if}
		{:else if waiting}<Loading text="Searching" />
		{:else if !failed}
			<EmptyState title="No project matches">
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

<style>
	.page {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 1.25rem;
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.top {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 1rem;
		padding: 0.75rem;
		border-radius: 1.25rem;
	}
	.top > :global(nav) {
		--gutter: 0rem;
	}
	.query {
		position: relative;
		display: flex;
		gap: 0.5rem;
	}
	.query > :global(svg) {
		position: absolute;
		top: 1.2rem;
		left: 1.1rem;
		color: var(--ink-2);
		pointer-events: none;
	}
	.query > :is(input, button) {
		height: 3.5rem;
		border-radius: 0.8rem;
	}
	.query > input {
		min-width: 0;
		padding-inline-start: 2.75rem;
		border-color: transparent;
		background: var(--ground);
		font-size: 1.125rem;
	}
	.shapes {
		display: flex;
		padding: 0.25rem;
		border-radius: 0.8rem;
		background: var(--ground);
	}
	.shapes label {
		display: grid;
		place-items: center;
		width: 2.75rem;
		border-radius: 0.6rem;
		color: var(--ink-2);
		cursor: pointer;
	}
	.shapes label:hover {
		color: var(--ink);
	}
	.shapes label:has(:checked) {
		background: var(--panel);
		color: var(--accent);
	}
	.shapes label:has(:focus-visible) {
		outline: var(--focus);
	}
	.toggle > :global(svg) {
		transition: transform 0.35s var(--spring);
	}
	.toggle[aria-expanded='true'] > :global(svg) {
		transform: rotate(180deg);
	}
	.filters {
		display: grid;
		align-content: start;
		gap: 1.5rem;
		padding: 1.25rem;
		border-radius: 1.25rem;
	}
	fieldset {
		display: grid;
		gap: 0.5rem;
		min-width: 0;
	}
	legend {
		margin-bottom: 0.5rem;
		font-weight: 600;
	}
	.filters .picks label {
		min-height: 2.1rem;
		padding-inline: 0.7rem;
		font-size: var(--small);
	}
	.results {
		align-content: start;
		gap: 1rem;
	}
	.on {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	.on button {
		min-height: 2.25rem;
		padding: 0 0.8rem;
		border-color: var(--line);
		border-radius: 0.6rem;
		font-weight: 400;
	}
	.on button > :global(svg) {
		width: 0.8rem;
	}
	.on .quiet {
		border-color: transparent;
	}
	.do {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		min-height: 2.5rem;
	}
	.sites {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem;
	}
	.do > button {
		max-width: 8rem;
	}
	.away {
		font-size: var(--small);
	}
	.more {
		justify-self: center;
	}
	.end {
		height: 0;
		margin-bottom: -1rem;
	}
	@container (max-width: 59.99rem) {
		.filters:not(.open) {
			display: none;
		}
	}
	@container (min-width: 60rem) {
		.page {
			grid-template-columns: minmax(0, 1fr) 19rem;
		}
		header,
		.top {
			grid-column: 1 / -1;
		}
		.top {
			padding: 1rem;
		}
		.toggle {
			display: none;
		}
		/* On the right, and there while the list goes by. */
		.filters {
			position: sticky;
			top: 0;
			grid-column: 2;
			grid-row: 3;
			align-self: start;
			max-height: calc(100dvh - 3.5rem);
			overflow-y: auto;
			scrollbar-width: thin;
		}
		.results {
			grid-column: 1;
			grid-row: 3;
		}
	}
</style>
