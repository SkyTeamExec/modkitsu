<script lang="ts">
	import { untrack } from 'svelte';
	import Badge from '#web/lib/components/Badge.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import Select from '#web/lib/components/Select.svelte';
	import { formatAgo, formatCount } from '#web/lib/content.ts';
	import { api, type Kind, type Project, type Query, type Source } from './api.ts';
	import Face from './Face.svelte';
	import { add, installPack } from './install.ts';
	import { app, back, go, instanceOf } from './state.svelte.ts';
	import { CONTENT, join, SITES, there, what } from './words.ts';
	let { kind: first = 'mod', into }: { kind?: Kind; into?: string } = $props();

	let kind = $state(untrack(() => first));
	let source = $state<Source | ''>((localStorage.getItem('source') as Source | null) ?? '');
	let words = $state('');
	let sort = $state<Query['sort']>('relevance');
	let target = $derived(into ? instanceOf(into) : undefined);
	let game = $derived(target?.game);
	let loader = $derived(target?.loader);
	// Modpacks of CurseForge have a form of their own.
	let sites = $derived(
		(Object.keys(SITES) as Source[]).filter((s) => kind !== 'modpack' || s !== 'curseforge')
	);
	let kinds = $derived(
		(Object.keys(CONTENT) as Kind[]).filter(
			(k) => !target || (k !== 'modpack' && (k !== 'mod' || target.loader !== 'vanilla'))
		)
	);

	let items = $state<Project[]>([]);
	let more = $state(false);
	let page = $state(1);
	let waiting = $state(true);
	let away = $state<Source[]>([]);
	let failed = $state(false);
	let run = 0;

	async function look(next: number) {
		const mine = ++run;
		waiting = true;
		const query: Query = {
			words: untrack(() => words.trim()),
			source: source && sites.includes(source) ? source : null,
			kind,
			game: game ?? null,
			loaders: kind === 'mod' && loader && loader !== 'vanilla' ? [loader] : [],
			sort,
			page: next
		};
		const found = await api.search({ query }).catch(() => null);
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
	$effect(() => {
		look(1);
		return () => clearTimeout(timer);
	});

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
	<form
		class="bar"
		onsubmit={(e) => {
			e.preventDefault();
			clearTimeout(timer);
			look(1);
		}}
	>
		<input
			type="search"
			bind:value={words}
			oninput={type}
			aria-label="Search {CONTENT[kind].many.toLowerCase()}"
			placeholder="Search {CONTENT[kind].many.toLowerCase()}"
		/>
		<div
			class="sort"
			onchange={(e) => {
				sort = (e.target as HTMLSelectElement).value as Query['sort'];
			}}
		>
			<Select
				name="sort"
				label="Sort by"
				value={sort}
				options={[
					{ value: 'relevance', label: 'Best match' },
					{ value: 'downloads', label: 'Most downloads' },
					{ value: 'updated', label: 'Updated last' }
				]}
			/>
		</div>
	</form>
	<div class="bar">
		<div class="picks" role="group" aria-label="Kind">
			{#each kinds as value (value)}
				<label><input type="radio" name="kind" {value} bind:group={kind} />{CONTENT[value].many}</label>
			{/each}
		</div>
		<div class="picks" role="group" aria-label="From">
			{#each ['', ...sites] as const as value (value)}
				<label>
					<input
						type="radio"
						name="source"
						checked={(sites.includes(source as Source) ? source : '') === value}
						onchange={() => {
							source = value;
							localStorage.setItem('source', source);
						}}
					/>{value ? SITES[value] : 'Everywhere'}
				</label>
			{/each}
		</div>
	</div>
	{#if failed}
		<div class="panel row" role="alert">
			<p>The search cannot be reached. Check your connection.</p>
			<button type="button" onclick={() => look(1)}>Try again</button>
		</div>
	{:else if away.length}
		<p class="muted away" role="status">
			Without {away.map((s) => SITES[s]).join(' and ')}, which {away.length > 1 ? 'do' : 'does'} not answer right
			now.
		</p>
	{/if}
	{#if items.length}
		<ul aria-busy={waiting}>
			{#each items as p (`${p.source}/${p.id}`)}
				<li>
					<button
						type="button"
						class="open"
						onclick={() =>
							go({ page: 'project', source: p.source, id: p.id, sources: p.sources, ...(into && { into }) })}
					>
						<Face src={p.icon} icon={p.kind ?? kind} />
						<span>
							<strong>{p.title}</strong>
							<span class="summary">{p.summary}</span>
							<span class="muted facts">
								{#each p.sources as at (at.source)}<Badge>{SITES[at.source]}</Badge>{/each}
								<span><Icon name="download" />{formatCount(p.downloads)} downloads</span>
								{#if p.updated}<span>Updated {formatAgo(p.updated)}</span>{/if}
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
					{:else if kind === 'modpack'}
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
				{#if source === 'modkitsu'}ModKitsu has nothing like this yet. Other sites may have it.
				{:else}Try fewer or other words.{/if}
			</p>
			{#if source === 'modkitsu'}
				<button type="button" onclick={() => (source = '')}>Search everywhere</button>
			{/if}
		</EmptyState>
	{/if}
</div>

<style>
	header {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0.75rem;
	}
	.bar input[type='search'] {
		flex: 1 1 16rem;
	}
	.sort {
		flex: 0 1 12rem;
	}
	/* The sky is behind them. */
	.picks label:not(:hover, :has(:checked)) {
		background: var(--surface);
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
		padding: 0.4rem 1rem 0.4rem 0.4rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
	}
	li > button:not(.open) {
		min-height: 2.35rem;
	}
	.open {
		flex: 1;
		align-items: start;
		justify-content: start;
		gap: 1rem;
		min-width: 0;
		padding: 0.6rem;
		border: 0;
		border-radius: 0.7rem;
		background: none;
		font-weight: 400;
		text-align: start;
		white-space: normal;
	}
	.open:hover {
		background: var(--hover);
	}
	.open > span:last-child {
		display: grid;
		gap: 0.2rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	strong {
		font-weight: 600;
	}
	.summary {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
	}
	.facts {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25rem 0.9rem;
		margin-top: 0.2rem;
		font-size: var(--small);
	}
	.facts > span {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
	}
	.away {
		font-size: var(--small);
	}
	.more {
		display: grid;
		justify-content: center;
	}
</style>
