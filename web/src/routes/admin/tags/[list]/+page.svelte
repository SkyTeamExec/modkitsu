<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Mark from '#lib/components/Mark.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Suggest from '#lib/components/Suggest.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { TYPES, type ProjectType } from '#lib/content.ts';
	import { at, submit, takes } from '#lib/form.ts';
	import { grouped } from '#lib/tags.ts';

	let { data, form } = $props();
	const lists = {
		loader: {
			one: 'loader',
			about: 'What versions of mods, plugins and packs are made for. Search and the version form offer them.',
			gone: 'Versions that name it keep it, but nobody can choose it any more.'
		},
		game_version: {
			one: 'Minecraft version',
			about: 'The versions people can choose for a file and in search, the newest first.',
			gone: 'Files that name it keep it, but nobody can choose it any more.'
		},
		category: {
			one: 'category',
			about: 'What projects are about. Their teams choose from these.',
			gone: 'Every project that has it loses it.'
		},
		disclosure: {
			one: 'content disclosure',
			about: 'What people should know before they download. Teams choose what applies to their project.',
			gone: 'Every project that has it loses it, with its note.'
		}
	};
	const tabs: [string, string][] = [
		['/admin/tags/loaders', 'Loaders'],
		['/admin/tags/versions', 'Minecraft versions'],
		['/admin/tags/categories', 'Categories'],
		['/admin/tags/disclosures', 'Content disclosures']
	];
	let list = $derived(lists[data.kind]);
	let version = $derived(data.kind === 'game_version');
	let refused = $derived(form && 'values' in form ? form : undefined);
	let editing = $derived(data.items.find((tag) => tag.id === refused?.values?.was) ?? data.editing);
	// Without scripts the address opens it, and a refused form.
	let open = $derived(data.asked || !!refused);
	function show(e: MouseEvent, tag?: (typeof data.items)[number]) {
		if (!takes(e)) return;
		refused = undefined;
		editing = tag;
		open = true;
	}
	let values = $derived(refused?.values ?? editing);
	let title = $derived(editing ? `Edit ${editing.name}` : `New ${list.one}`);
	const codes = [
		'tag_exists',
		...['id', 'name', 'heading', 'description', 'icon', 'position'].map((f) => `invalid_${f}`)
	];
	let kind = $derived(data.kind);
	// Each list starts without a search; the tabs keep this page.
	let typed = $derived(kind && '');
	let shown = $derived(
		data.items.filter((tag) =>
			`${tag.name} ${tag.id} ${tag.heading}`.toLowerCase().includes(typed.trim().toLowerCase())
		)
	);
	let named = $derived(tabs.find(([href]) => href === page.url.pathname)?.[1] ?? 'List');
	/** Versions stand together by their release, such as 1.21. */
	const release = (id: string) => id.match(/^1\.\d+|^\d+(?=\.)/)?.[0] ?? 'Others';
	let groups = $derived(version ? [...Map.groupBy(shown, ({ id }) => release(id))] : grouped(shown));
	const headings = $derived([...new Set(data.items.map((tag) => tag.heading).filter(Boolean))]);
</script>

<Head title={named} />

<div class="stack">
	<header>
		<h1>Lists</h1>
		<p>{list.about}</p>
	</header>
	<Tabs label="Lists" {tabs} />

	<div class="bar">
		<label class="needs-js">
			<span class="visually-hidden">Find in the list</span>
			<input type="search" placeholder="Find a {list.one}" autocomplete="off" bind:value={typed} />
		</label>
		<a class="button primary" href="?new" onclick={(e) => show(e)}><Icon name="plus" />Add {list.one}</a>
	</div>
	<Problem problem={form && 'removal' in form ? form.removal : undefined} />
	{#each groups as [heading, tags] (heading)}
		<section aria-label={heading || named}>
			{#if heading}<h2>{heading}</h2>{/if}
			<ul class={data.kind}>
				{#each tags as tag (tag.id)}
					<li>
						{#if !version}<span class="mark"><Mark svg={tag.icon} /></span>{/if}
						<div>
							<strong>{tag.name}</strong>
							{#if tag.description}<p>{tag.description}</p>{/if}
							{#if tag.types.length}
								<p class="types">
									{#each tag.types as type (type)}
										<span data-tip={TYPES[type].many}>
											<Icon name={type} /><span class="visually-hidden">{TYPES[type].many}</span>
										</span>
									{/each}
								</p>
							{:else if data.kind === 'loader' || data.kind === 'category'}
								<p>Every type of project</p>
							{/if}
						</div>
						<form method="POST" action="?/remove" {@attach enhance(submit(`${tag.name} deleted`))}>
							<a
								class="button quiet"
								href="?edit={encodeURIComponent(tag.id)}"
								data-tip="Edit"
								onclick={(e) => show(e, tag)}
							>
								<Icon name="edit" /><span class="visually-hidden">Edit {tag.name}</span>
							</a>
							<button
								class="quiet danger"
								name="id"
								value={tag.id}
								data-tip="Delete"
								data-confirm="Delete {tag.name}? {list.gone}"
								data-action="Delete"
							>
								<Icon name="trash" /><span class="visually-hidden">Delete {tag.name}</span>
							</button>
						</form>
					</li>
				{/each}
			</ul>
		</section>
	{:else}
		{#if typed}<p class="muted">Nothing on the list is called that.</p>
		{:else}
			<EmptyState title="The list is empty"><p>Add the first {list.one}.</p></EmptyState>
		{/if}
	{/each}
</div>

<Dialog bind:open {title}>
	{#key `${data.kind} ${editing?.id}`}
		<form
			method="POST"
			action="?/save"
			class="stack"
			{@attach enhance(submit(editing ? 'Saved' : 'Added', { reset: true }))}
		>
			<input type="hidden" name="was" value={editing?.id ?? ''} />
			<div class={{ pair: !version }}>
				{#if !version}
					<Field label="Name" error={at(refused?.problem, 'invalid_name')}>
						{#snippet control(attrs)}
							<input name="name" maxlength="50" required value={values?.name ?? ''} {...attrs} />
						{/snippet}
					</Field>
				{/if}
				<Field
					label={version ? 'Version' : 'Id'}
					hint={version
						? 'For example 1.21.4 or 24w14a'
						: 'Used in links and by programs. Left empty, it is made from the name.'}
					error={at(refused?.problem, 'invalid_id', 'tag_exists')}
				>
					{#snippet control(attrs)}
						<input
							name="id"
							maxlength="32"
							required={version || !!editing}
							autocomplete="off"
							autocapitalize="none"
							spellcheck="false"
							value={values?.id ?? ''}
							{...attrs}
						/>
					{/snippet}
				</Field>
			</div>
			{#if data.kind === 'category' || data.kind === 'disclosure'}
				<Field label="Description" error={at(refused?.problem, 'invalid_description')}>
					{#snippet control(attrs)}
						<textarea name="description" maxlength="300" rows="3" {...attrs}
							>{values?.description ?? ''}</textarea
						>
					{/snippet}
				</Field>
			{/if}
			{#if !version}
				<Field
					label="Icon"
					hint="The text of an SVG file with plain shapes. currentColor takes the colour of the text."
					error={at(refused?.problem, 'invalid_icon')}
				>
					{#snippet control(attrs)}
						<textarea name="icon" rows="4" spellcheck="false" placeholder="<svg viewBox=…" {...attrs}
							>{values?.icon ?? ''}</textarea
						>
					{/snippet}
				</Field>
			{/if}
			{#if data.kind === 'loader' || data.kind === 'category'}
				<fieldset>
					<legend>Offered for</legend>
					<div class="picks">
						{#each Object.entries(TYPES) as [type, { many }] (type)}
							<label>
								<input
									type="checkbox"
									name="types"
									value={type}
									checked={values?.types.includes(type as ProjectType)}
								/><Icon name={type as ProjectType} />{many}
							</label>
						{/each}
					</div>
					<p class="muted">None chosen means all of them.</p>
				</fieldset>
			{/if}
			<div class={{ pair: data.kind === 'loader' || data.kind === 'category' }}>
				{#if data.kind === 'loader' || data.kind === 'category'}
					<Field
						label="Heading"
						hint="Search makes a filter of its own out of each heading, such as Resolution."
						error={at(refused?.problem, 'invalid_heading')}
					>
						{#snippet control(attrs)}
							<Suggest
								name="heading"
								label="Headings"
								options={headings}
								maxlength={30}
								value={values?.heading ?? ''}
								{...attrs}
							/>
						{/snippet}
					</Field>
				{/if}
				<Field
					label="Position"
					hint={version
						? 'Smaller numbers come first. Versions with the same number are sorted by themselves.'
						: 'Smaller numbers come first, then the alphabet.'}
					error={at(refused?.problem, 'invalid_position')}
				>
					{#snippet control(attrs)}
						<input
							name="position"
							inputmode="numeric"
							autocomplete="off"
							value={values?.position ?? 0}
							{...attrs}
						/>
					{/snippet}
				</Field>
			</div>
			{#if editing}<p class="muted">Projects and files that use it follow a new id by themselves.</p>{/if}
			<Problem problem={refused?.problem} fields={codes} />
			<div class="answers">
				<a class="button" href={page.url.pathname} onclick={(e) => takes(e) && (open = false)}>Cancel</a>
				<button class="primary">{editing ? 'Save' : 'Add'}</button>
			</div>
		</form>
	{/key}
</Dialog>

<style>
	header p {
		margin-top: 0.35rem;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0.75rem;
	}
	.bar label {
		flex: 1 1 14rem;
		max-width: 26rem;
	}
	h2 {
		margin-bottom: 0.75rem;
		font-size: 1.125rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(19rem, 100%), 1fr));
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	.game_version {
		grid-template-columns: repeat(auto-fill, minmax(10.5rem, 1fr));
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.9rem;
		padding: 0.75rem 0.5rem 0.75rem 0.9rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
	}
	.game_version li {
		padding-block: 0.25rem;
	}
	.mark {
		display: grid;
		place-items: center;
		flex: none;
		width: 2.5rem;
		height: 2.5rem;
		border-radius: 0.7rem;
		background: var(--ground);
		font-size: 1.2rem;
	}
	li > div {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	li p {
		color: var(--ink-2);
		font-size: var(--small);
	}
	strong {
		font-weight: 600;
	}
	.types {
		display: flex;
		gap: 0.6rem;
		margin-top: 0.3rem;
		font-size: 1rem;
	}
	.types > span {
		display: flex;
	}
	li form {
		display: flex;
		flex: none;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
		gap: 1rem;
	}
	fieldset {
		display: grid;
		gap: 0.5rem;
	}
	fieldset p {
		font-size: var(--small);
	}
	.stack ~ :global(dialog) {
		--dialog: 38rem;
	}
	textarea[name='icon'] {
		max-height: 12rem;
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: var(--small);
		overflow-wrap: anywhere;
	}
</style>
