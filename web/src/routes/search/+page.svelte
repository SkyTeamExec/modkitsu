<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import Select from '#lib/components/Select.svelte';
	import Suggest from '#lib/components/Suggest.svelte';
	import Types from '#lib/components/Types.svelte';
	import { fox } from '#lib/fox/home.svelte.ts';
	import { GAME_VERSIONS, LOADERS, loaderName, SIDES, TYPES, type ProjectType } from '#lib/content.ts';

	let { data } = $props();
	let f = $derived(data.filters);
	let title = $derived(TYPES[f.type as ProjectType]?.many ?? 'Explore');
	let versionError = $derived(
		data.problem?.code === 'invalid_game_version' ? 'Write a version such as 1.21.4' : undefined
	);
	// A loader this page does not list can still come from a link.
	let loaders = $derived(f.loader && !LOADERS.includes(f.loader) ? [...LOADERS, f.loader] : LOADERS);

	const link = (path: string, change: Record<string, string>) => {
		const pairs = Object.entries({ ...data.filters, page: '', ...change }).filter(([, value]) => value);
		return pairs.length ? `${path}?${new URLSearchParams(pairs)}` : path;
	};
	const any = { value: '', label: 'Any' };
	// The fox noticed too.
	$effect(() => {
		if (!data.items.length && !data.problem) fox.tell('nothing');
	});
	let onward = $derived(link('', { q: '', type: '', side: '', sort: '' }));
</script>

<svelte:head>
	<title>{f.q ? `${f.q}: search` : title} | ModKitsu</title>
	<meta
		name="description"
		content="Search mods, plugins and packs by name, by what they do, by Minecraft version and by loader."
	/>
</svelte:head>

<div class="stack">
	<h1>{title}</h1>

	<Types type={f.type} href={(type) => link('/search', { type })} />

	<form
		role="search"
		data-sveltekit-reset="false"
		onchange={(e) => e.currentTarget.requestSubmit()}
		onformdata={({ formData }) => {
			// Keeps the address short.
			for (const [name, value] of [...formData]) if (!value) formData.delete(name);
		}}
	>
		{#if f.type}<input type="hidden" name="type" value={f.type} />{/if}
		<div class="query">
			<input
				type="search"
				name="q"
				value={f.q}
				maxlength="200"
				aria-label="Search projects"
				placeholder="A name, or what it should do"
			/>
			<button>Search</button>
		</div>
		<div class="filters">
			<Field label="Minecraft version" error={versionError}>
				{#snippet control(attrs)}
					<Suggest
						name="game_version"
						label="Minecraft versions"
						options={GAME_VERSIONS}
						value={f.game_version}
						maxlength={32}
						placeholder="Any"
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Field label="Loader">
				{#snippet control(attrs)}
					<Select
						name="loader"
						label="Loader"
						value={f.loader}
						options={[any, ...loaders.map((value) => ({ value, label: loaderName(value) }))]}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Field label="Runs on">
				{#snippet control(attrs)}
					<Select
						name="side"
						label="Runs on"
						value={f.side}
						options={[any, ...Object.entries(SIDES).map(([value, label]) => ({ value, label }))]}
						{...attrs}
					/>
				{/snippet}
			</Field>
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
		</div>
	</form>

	<div class="results stack">
		<h2 class="visually-hidden">Results</h2>
		<p role="status" class={data.items.length ? 'muted' : 'visually-hidden'}>
			{#if data.items.length}
				{data.total >= 1000 ? 'More than 1000' : data.total}
				{data.total === 1 ? 'project' : 'projects'}{data.last > 1
					? `, page ${data.page} of ${data.last}`
					: ''}
			{:else}
				{versionError ?? data.problem?.detail ?? 'No projects'}
			{/if}
		</p>
		{#if data.problem}
			{#if !versionError}<Notice><p>{data.problem.detail}</p></Notice>{/if}
		{:else if data.items.length}
			<ProjectList items={data.items} query={onward} />
		{:else}
			<EmptyState title="No project matches">
				<p>Try fewer filters or other words. You can also describe what you want the mod to do.</p>
				<a class="button" href="/search">Clear search and filters</a>
			</EmptyState>
		{/if}

		{#if data.last > 1}
			<Pager
				current={data.page}
				last={data.last}
				href={(n) => link('/search', { page: n > 1 ? String(n) : '' })}
			/>
		{/if}
	</div>
</div>

<style>
	form,
	.filters {
		display: grid;
		gap: 1rem;
	}
	.query {
		display: flex;
		gap: 0.5rem;
	}
	.filters {
		grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
	}
	.results {
		gap: 1rem;
	}
	/* Filters stay at hand beside the results; the search box spans both. */
	@media (min-width: 64rem) {
		.stack:not(.results) {
			grid-template-columns: 15rem minmax(0, 1fr);
			column-gap: 2.5rem;
		}
		h1,
		.stack:not(.results) > :global(nav),
		.query {
			grid-column: 1 / -1;
		}
		form {
			display: contents;
		}
		.query {
			max-width: none;
		}
		.filters {
			position: sticky;
			top: 1.5rem;
			grid-template-columns: 1fr;
			align-self: start;
		}
	}
</style>
