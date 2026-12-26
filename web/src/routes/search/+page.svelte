<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { glide } from '#lib/motion.ts';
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
		const pairs = Object.entries({ ...data.filters, cursor: '', ...change }).filter(([, value]) => value);
		return pairs.length ? `${path}?${new URLSearchParams(pairs)}` : path;
	};
	const slide = glide();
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

	<nav class="types" aria-label="Type">
		{#each [['', 'Everything'], ...Object.entries(TYPES).map( ([type, { many }]) => [type, many] )] as [type, label] (type)}
			<a
				href={link('/search', { type: type! })}
				aria-current={f.type === type ? 'true' : undefined}
				data-sveltekit-noscroll
			>
				{#if f.type === type}<span {@attach slide}></span>{/if}
				{#if type}<Icon name={type as ProjectType} />{/if}{label}
			</a>
		{/each}
	</nav>

	<form
		role="search"
		data-sveltekit-keepfocus
		data-sveltekit-noscroll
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
					<input
						name="game_version"
						value={f.game_version}
						list="versions"
						maxlength="32"
						placeholder="Any"
						autocomplete="off"
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Field label="Loader">
				{#snippet control(attrs)}
					<select name="loader" value={f.loader} {...attrs}>
						<option value="">Any</option>
						{#each loaders as value (value)}<option {value}>{loaderName(value)}</option>{/each}
					</select>
				{/snippet}
			</Field>
			<Field label="Runs on">
				{#snippet control(attrs)}
					<select name="side" value={f.side} {...attrs}>
						<option value="">Any</option>
						{#each Object.entries(SIDES) as [value, label] (value)}<option {value}>{label}</option>{/each}
					</select>
				{/snippet}
			</Field>
			<Field label="Sort by">
				{#snippet control(attrs)}
					<select name="sort" value={f.sort === 'relevance' ? '' : f.sort} {...attrs}>
						<option value="">Relevance</option>
						<option value="updated">Recently updated</option>
					</select>
				{/snippet}
			</Field>
		</div>
		<datalist id="versions">
			{#each GAME_VERSIONS as value (value)}<option {value}></option>{/each}
		</datalist>
	</form>

	<div class="results stack">
		<h2 class="visually-hidden">Results</h2>
		<p role="status" class={data.items.length ? 'muted' : 'visually-hidden'}>
			{#if data.items.length}
				{data.items.length} {data.items.length === 1 ? 'project' : 'projects'} on this page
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

		{#if f.cursor || data.next}
			<nav class="row" aria-label="Pages">
				{#if f.cursor}<a class="button" href={link('/search', {})}>First page</a>{/if}
				{#if data.next}<a class="button" rel="next" href={link('/search', { cursor: data.next })}>
						Next page
					</a>{/if}
			</nav>
		{/if}
	</div>
</div>

<style>
	.types {
		display: flex;
		gap: 0.25rem;
		margin-inline: -1rem;
		padding: 0.25rem 1rem;
		overflow-x: auto;
		scrollbar-width: none;
	}
	.types a {
		position: relative;
		isolation: isolate;
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
		flex: none;
		min-height: 2.75rem;
		padding: 0 1.1rem;
		border-radius: 99rem;
		color: var(--ink-2);
		text-decoration: none;
	}
	.types a:hover {
		color: var(--ink);
	}
	.types a[aria-current] {
		color: var(--ground);
	}
	.types span {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 99rem;
		background: var(--ink);
		transform-origin: left;
	}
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
		.types,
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
			top: 5.75rem;
			grid-template-columns: 1fr;
			align-self: start;
		}
	}
</style>
