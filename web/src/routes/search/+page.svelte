<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { tick } from 'svelte';
	import { page } from '$app/state';
	import { browsing } from '#lib/seo.ts';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Picks from '#lib/components/Picks.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Select from '#lib/components/Select.svelte';
	import Types from '#lib/components/Types.svelte';
	import { fox } from '#lib/fox/home.svelte.ts';
	import { SIDES, TYPES, type ProjectType } from '#lib/content.ts';
	import { categoryName, loaderName, offered } from '#lib/tags.ts';
	import type { Listed } from '#lib/server/projects.ts';

	let { data } = $props();
	let f = $derived(data.filters);
	let title = $derived(TYPES[f.type as ProjectType]?.many ?? 'Explore');
	let kinds = $derived(TYPES[f.type as ProjectType]?.many.toLowerCase() ?? 'mods, plugins and packs');

	let versionName = $derived((id: string) => data.versions.find((v) => v.id === id)?.name ?? id);
	const sides = (['client', 'server', 'both'] as const).map((id) => ({ id, name: SIDES[id], icon: id }));
	const marked = (list: typeof data.loaders) =>
		offered(list, f.type).map(({ id, name, icon }) => ({ id, name, svg: icon }));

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
	const without = (name: 'game_version' | 'loader' | 'side' | 'category', value: string) =>
		link('/search', { [name]: f[name].filter((v) => v !== value) });
	let chips = $derived([
		...(f.q ? [{ label: `“${f.q}”`, off: link('/search', { q: '' }) }] : []),
		...f.game_version.map((v) => ({ label: versionName(v), off: without('game_version', v) })),
		...f.loader.map((v) => ({ label: loaderName(v), off: without('loader', v) })),
		...f.side.map((v) => ({ label: SIDES[v as keyof typeof SIDES] ?? v, off: without('side', v) })),
		...f.category.map((v) => ({ label: categoryName(v), off: without('category', v) }))
	]);
	let chosen = $derived(f.game_version.length + f.loader.length + f.side.length + f.category.length);
	// A download page is about one version and one loader.
	const only = (values: string[]) => (values.length === 1 ? values : []);
	let onward = $derived(
		link('', {
			...{ q: '', type: '', side: '', category: '', sort: '' },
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
	let tail = $derived.by(() => ({ items: [] as Listed[], next: data.next }));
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
			const { items: found, next }: { items: Listed[]; next: string | null } = await response.json();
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
		restore: async (was: { items: Listed[]; next: string | null; y: number }) => {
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
	<h1>{title}</h1>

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
			<Types type={f.type} href={(type) => link('/search', { type })} />
			{#if f.type}<input type="hidden" name="type" value={f.type} />{/if}
			<div class="query">
				<Icon name="search" />
				<input
					type="search"
					name="q"
					value={f.q}
					maxlength="200"
					aria-label="Search projects"
					placeholder="A name, or what it should do"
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
			<Picks name="loader" legend="Loader" options={marked(data.loaders)} on={f.loader} keep={4} />
			<Picks name="side" legend="Runs on" options={sides} on={f.side} />
			<Picks
				name="game_version"
				legend="Minecraft version"
				options={data.versions}
				on={f.game_version}
				keep={8}
			/>
			<Picks name="category" legend="Category" options={marked(data.categories)} on={f.category} />
		</div>
	</form>

	<div class="results stack" bind:this={results}>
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
