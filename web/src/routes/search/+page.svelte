<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { tick } from 'svelte';
	import { page } from '$app/state';
	import { browsing } from '#lib/seo.ts';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pack from '#lib/components/story/Pack.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Facet from '#lib/components/Facet.svelte';
	import Suggest from '#lib/components/Suggest.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Select from '#lib/components/Select.svelte';
	import Types from '#lib/components/Types.svelte';
	import { findProjects } from '#lib/find.ts';
	import { fox } from '#lib/fox/home.svelte.ts';
	import { SIDES, TYPES, type ProjectType } from '#lib/content.ts';
	import { categoryName, grouped, loaderName, offered } from '#lib/tags.ts';
	import type { Card } from '#lib/shapes.ts';

	let { data } = $props();
	let f = $derived(data.filters);
	let title = $derived(TYPES[f.type as ProjectType]?.many ?? 'Explore');
	let kinds = $derived(TYPES[f.type as ProjectType]?.many.toLowerCase() ?? 'mods, plugins and packs');

	let versionName = $derived((id: string) => data.versions.find((v) => v.id === id)?.name ?? id);
	type Name = keyof NonNullable<typeof data.counts>;
	const count = (name: Name, id: string) => (data.counts ? (data.counts[name][id] ?? 0) : undefined);
	let sides = $derived(
		(['client', 'server', 'both'] as const).map((id) => ({
			...{ id, name: SIDES[id], icon: id },
			count: count('side', id)
		}))
	);
	// Only these run on either side; a plugin, for one, always runs on a server.
	const sided = (type: string) => ['', 'mod', 'modpack'].includes(type);
	/**
	 * The filters that one list gives for a type, one for each heading. While no type is chosen, those
	 * that only make sense for one of them are left out, unless something in them is chosen.
	 */
	const facets = (name: 'loader' | 'category', legend: string, list: typeof data.loaders) => {
		const chosen = [...f[name], ...f[`not_${name}`]];
		const fits = offered(list, f.type).map((tag) => tag.id);
		const groups = grouped(list.filter((tag) => fits.includes(tag.id) || chosen.includes(tag.id)))
			.map(([heading, tags]) => ({
				legend: heading || legend,
				common: !heading,
				options: tags.map(({ id, name: label, icon }) => ({
					...{ id, name: label, svg: icon },
					count: count(name, id)
				}))
			}))
			.filter(
				({ common, options }) =>
					// A single choice is none.
					options.some((o) => chosen.includes(o.id)) || ((f.type || common) && options.length > 1)
			);
		// One that is no longer on the list can still be in a link.
		const gone = chosen.filter((id) => !list.some((tag) => tag.id === id));
		if (gone.length)
			groups.unshift({
				legend,
				common: true,
				options: gone.map((id) => ({ id, name: id, svg: '', count: 0 }))
			});
		return groups;
	};
	let loaders = $derived(facets('loader', 'Loader', data.loaders));
	let categories = $derived(facets('category', 'Category', data.categories));
	// Newest first, but those that lead to something before the others: most lists only show the first few.
	const leads = (id: string) => Number(count('game_version', id) !== 0 || f.game_version.includes(id));
	let versions = $derived(
		[
			...data.versions,
			...f.game_version.filter((v) => !data.versions.some((o) => o.id === v)).map((id) => ({ id, name: id }))
		].sort((a, b) => leads(b.id) - leads(a.id))
	);

	type Change = Partial<Record<keyof typeof data.filters, string | string[]>> & { cursor?: string };
	const query = (change: Change = {}) =>
		new URLSearchParams(
			Object.entries({ ...data.filters, ...change })
				.flatMap(([name, value]) => [value].flat().map((v) => [name, v!]))
				.filter(([, value]) => value)
		).toString();
	const link = (path: string, change: Change) => {
		const asked = query(change);
		return asked ? `${path}?${asked}` : path;
	};
	type Many = 'game_version' | 'loader' | 'not_loader' | 'side' | 'category' | 'not_category';
	const without = (name: Many, value: string) =>
		link('/search', { [name]: f[name].filter((v) => v !== value) });
	/** Without what one filter has chosen. */
	const cleared = (name: 'loader' | 'category', options: { id: string }[]) => {
		const rest = (ids: string[]) => ids.filter((id) => !options.some((o) => o.id === id));
		return link('/search', { [name]: rest(f[name]), [`not_${name}`]: rest(f[`not_${name}`]) });
	};
	/** Another type has other filters: what it does not know is not taken along. */
	const typed = (type: string) => {
		const known = (list: typeof data.loaders, ids: string[]) =>
			ids.filter((id) => offered(list, type).some((tag) => tag.id === id));
		return link('/search', {
			...{ type, side: sided(type) ? f.side : [] },
			...{ loader: known(data.loaders, f.loader), not_loader: known(data.loaders, f.not_loader) },
			category: known(data.categories, f.category),
			not_category: known(data.categories, f.not_category)
		});
	};
	let chips = $derived([
		...(f.q ? [{ label: `“${f.q}”`, off: link('/search', { q: '' }) }] : []),
		...f.game_version.map((v) => ({ label: versionName(v), off: without('game_version', v) })),
		...f.loader.map((v) => ({ label: loaderName(v), off: without('loader', v) })),
		...f.not_loader.map((v) => ({ label: `Not ${loaderName(v)}`, off: without('not_loader', v) })),
		...f.side.map((v) => ({ label: SIDES[v as keyof typeof SIDES] ?? v, off: without('side', v) })),
		...f.category.map((v) => ({ label: categoryName(v), off: without('category', v) })),
		...f.not_category.map((v) => ({ label: `Not ${categoryName(v)}`, off: without('not_category', v) })),
		...(f.depends_on
			? [{ label: `Works with ${f.depends_on}`, off: link('/search', { depends_on: '' }) }]
			: [])
	]);
	let chosen = $derived(chips.length - (f.q ? 1 : 0));
	// A download page is about one version and one loader.
	const only = (values: string[]) => (values.length === 1 ? values : []);
	let onward = $derived(
		link('', {
			...{ q: '', type: '', side: '', category: '', sort: '' },
			...{ not_loader: '', not_category: '', depends_on: '' },
			...{ game_version: only(f.game_version), loader: only(f.loader) }
		})
	);
	// On a phone the filters open on demand.
	let shown = $state(false);

	// The fox noticed too.
	$effect(() => {
		if (!data.items.length && !data.problem) fox.tell('nothing');
	});

	// What was loaded while scrolling. It starts over with every new search.
	let tail = $derived.by(() => ({ items: [] as Card[], next: data.next }));
	let items = $derived([...data.items, ...tail.items]);
	let loading = $state(false);
	let failed = $derived.by(() => !data);
	let results: HTMLElement;

	async function more(byHand = false) {
		const asked = tail;
		if (loading || !asked.next) return;
		loading = true;
		failed = false;
		try {
			const response = await fetch(`/search/more?${query({ cursor: asked.next })}`);
			if (!response.ok) throw new Error(String(response.status));
			const { items: found, next }: { items: Card[]; next: string | null } = await response.json();
			// Another search began meanwhile.
			if (tail === asked) {
				const known = new Set(items.map((item) => item.id));
				const fresh = found.filter((item) => !known.has(item.id));
				tail = { items: [...asked.items, ...fresh], next };
				await tick();
				// The link moved on, so the keyboard goes to what it brought.
				if (byHand && fresh[0])
					results.querySelector<HTMLElement>(`[data-id="${fresh[0].id}"] a`)?.focus({ preventScroll: true });
			}
		} catch {
			failed = tail === asked;
		}
		loading = false;
		// What came from another search did not count; look again for this one.
		if (tail !== asked && near) void more();
	}
	let near = false;
	/** Loads on before the end comes into view. */
	function reach(end: HTMLElement) {
		const seen = new IntersectionObserver(
			([entry]) => {
				near = entry!.isIntersecting;
				if (near && !failed) void more();
			},
			{ rootMargin: '0px 0px 800px' }
		);
		seen.observe(end);
		return () => {
			seen.disconnect();
			near = false;
		};
	}

	// Back from a project, the list is as long as it was, and at the same place.
	export const snapshot = {
		capture: () => ({ ...tail, y: scrollY }),
		restore: async (was: { items: Card[]; next: string | null; y: number }) => {
			if (!was.items.length) return;
			tail = { items: was.items, next: was.next };
			await tick();
			scrollTo({ top: was.y, behavior: 'instant' });
		}
	};
</script>

<Head
	title={f.q ? `${f.q}: search` : `Minecraft ${kinds}`}
	about="Search Minecraft {kinds} by name, by what they do, by game version and by loader. Every file is scanned before it can be downloaded."
	index={browsing(page.url) && (!f.type || f.type in TYPES)}
/>

<div class="page">
	{#if f.type === 'modpack'}
		<header class="panel packs">
			<div class="stack">
				<h1>{title}</h1>
				<p>
					A modpack is a whole set of mods that play well together. Add one to the launcher, or put your own
					together here.
				</p>
				<div class="row">
					<a class="button primary" href="/modpacks/new"><Icon name="plus" />Make your own modpack</a>
					<a class="button" href="/launcher"><Icon name="download" />Get the launcher</a>
				</div>
			</div>
			<Pack />
		</header>
	{:else}
		<h1>{title}</h1>
	{/if}

	<form
		role="search"
		data-sveltekit-reset="false"
		onchange={(e) => e.currentTarget.requestSubmit()}
		onformdata={({ formData }) => {
			// Keeps the address short.
			for (const name of new Set(formData.keys())) {
				const given = formData.getAll(name).filter(Boolean);
				formData.delete(name);
				for (const value of given) formData.append(name, value);
			}
		}}
	>
		<div class="panel top">
			<Types type={f.type} href={typed} />
			{#if f.type}<input type="hidden" name="type" value={f.type} />{/if}
			<div class="query">
				<Icon name="search" />
				<input
					type="search"
					name="q"
					value={f.q}
					maxlength="200"
					aria-label="Search projects"
					placeholder="Name or purpose"
				/>
				<button class="primary">Search</button>
			</div>
			<button
				type="button"
				class="needs-js toggle"
				aria-expanded={shown}
				aria-controls="filters"
				onclick={() => (shown = !shown)}
			>
				Filters{chosen ? ` (${chosen})` : ''}<Icon name="down" />
			</button>
		</div>

		<div class={['panel', 'filters', { shown }]} id="filters">
			<a class="skip button" href="#results">Skip to results</a>
			<Field label="Sort by">
				{#snippet control(attrs)}
					<Select
						name="sort"
						label="Sort by"
						value={f.sort === 'relevance' ? '' : f.sort}
						options={[
							{ value: '', label: 'Relevance' },
							{ value: 'downloads', label: 'Most downloads' },
							{ value: 'updated', label: 'Recently updated' }
						]}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Facet
				name="game_version"
				legend="Minecraft version"
				options={versions.map((v) => ({ ...v, count: count('game_version', v.id) }))}
				on={f.game_version}
				wide
				clear={link('/search', { game_version: [] })}
			/>
			{#each loaders as { legend, options } (legend)}
				<Facet
					{legend}
					{options}
					name="loader"
					on={f.loader}
					off={f.not_loader}
					clear={cleared('loader', options)}
				/>
			{/each}
			{#if sided(f.type) || f.side.length}
				<Facet
					name="side"
					legend="Runs on"
					options={sides}
					on={f.side}
					clear={link('/search', { side: [] })}
				/>
			{/if}
			{#each categories as { legend, options } (legend)}
				<Facet
					{legend}
					{options}
					name="category"
					on={f.category}
					off={f.not_category}
					clear={cleared('category', options)}
				/>
			{/each}
			<Field
				label={f.type === 'modpack' ? 'Contains' : 'Works with'}
				hint="A project it needs, can use or contains."
			>
				{#snippet control(attrs)}
					<Suggest
						name="depends_on"
						label="Projects"
						find={findProjects}
						value={f.depends_on}
						placeholder="Type the name of a project"
						autocapitalize="none"
						spellcheck="false"
						{...attrs}
					/>
				{/snippet}
			</Field>
		</div>
	</form>

	<div class="results stack" id="results" tabindex="-1" bind:this={results}>
		<h2 class="visually-hidden">Results</h2>
		<div class="said">
			<p role="status" class={{ 'visually-hidden': !items.length }}>
				{#if items.length && data.total !== null}
					{data.total >= 1000 ? 'More than 1000' : data.total}
					{data.total === 1 ? 'project' : 'projects'}{tail.next && tail.items.length
						? `, ${items.length} shown`
						: ''}
				{:else if items.length}
					More projects
				{:else}
					{data.problem?.detail ?? 'No projects'}
				{/if}
			</p>
			{#each chips as { label, off } (off)}
				<a class="button chip" href={off} data-sveltekit-reset="false">
					<span class="visually-hidden">Remove </span>{label}<Icon name="close" />
				</a>
			{/each}
			{#if chips.length > 1}
				<a class="button quiet chip" href={f.type ? `/search?type=${f.type}` : '/search'}>Clear all</a>
			{/if}
		</div>
		{#if data.problem}
			<Notice><p>{data.problem.detail}</p></Notice>
		{:else if items.length}
			<ProjectList {items} query={onward} cards />
		{:else}
			<EmptyState title="No project matches">
				<p>Try fewer filters or other words. You can also describe what you want the mod to do.</p>
				<a class="button" href="/search">Clear search and filters</a>
			</EmptyState>
		{/if}

		{#if tail.next}
			<!-- Attached anew for every stretch: a short one may leave the end in view. -->
			{#key tail.next}<div class="end" {@attach reach}></div>{/key}
			{#if failed}<Notice tone="bad"><p>More projects could not be loaded.</p></Notice>{/if}
			<!-- Without JavaScript it leads to a page with the next ones. -->
			<a
				class="button more"
				href={link('/search', { cursor: tail.next })}
				aria-busy={loading}
				onclick={(e) => {
					if (e.ctrlKey || e.metaKey || e.shiftKey) return;
					e.preventDefault();
					void more(true);
				}}
			>
				{failed ? 'Try again' : loading ? 'Loading more' : 'Load more'}
			</a>
		{/if}
	</div>
</div>

<style>
	.page {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 1.5rem;
	}
	.packs {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 2rem;
		padding: 1.5rem 2rem;
		border-radius: 1.25rem;
	}
	.packs > div {
		gap: 1rem;
		max-width: 32rem;
	}
	.packs p {
		margin: 0;
		color: var(--ink-2);
	}
	.packs > :global(svg) {
		flex: none;
		width: 15rem;
	}
	@container (max-width: 40rem) {
		.packs {
			padding: 1.25rem;
		}
		.packs > :global(svg) {
			display: none;
		}
	}
	/* Its two panels stand in the grid of the page. */
	form {
		display: contents;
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
	@media (max-width: 30rem) {
		.query > :global(svg) {
			left: 0.8rem;
		}
		.query > input {
			padding-inline: 2.4rem 0.25rem;
			font-size: 1rem;
		}
	}
	.toggle > :global(svg) {
		transition: transform 0.35s var(--spring);
	}
	.toggle[aria-expanded='true'] > :global(svg) {
		transform: rotate(180deg);
	}
	.filters {
		display: grid;
		gap: 1.5rem;
		align-content: start;
		padding: 1.25rem;
		border-radius: 1.25rem;
	}
	.results {
		gap: 1rem;
	}
	.said {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		min-height: 2.25rem;
	}
	.said p {
		margin-inline-end: 0.5rem;
		font-weight: 500;
	}
	.chip {
		min-height: 2.25rem;
		padding: 0 0.8rem;
		border-color: var(--line);
		border-radius: 0.6rem;
		font-weight: 400;
	}
	.chip > :global(svg) {
		width: 0.8rem;
	}
	.chip.quiet {
		border-color: transparent;
	}
	.more {
		justify-self: center;
	}
	.end {
		height: 0;
		margin-bottom: -1rem;
	}
	@container (max-width: 59.99rem) {
		@media not (scripting: none) {
			.filters:not(.shown) {
				display: none;
			}
		}
	}
	@container (min-width: 60rem) {
		.page {
			grid-template-columns: minmax(0, 1fr) 19rem;
		}
		h1,
		.packs,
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
			top: 5.5rem;
			grid-column: 2;
			grid-row: 3;
			align-self: start;
			max-height: calc(100vh - 6.5rem);
			overflow-y: auto;
			scrollbar-width: thin;
		}
		.results {
			grid-column: 1;
			grid-row: 3;
		}
	}
</style>
