<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Mark from '#lib/components/Mark.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { TYPES, type ProjectType } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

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
	let editing = $derived(data.editing);
	let refused = $derived(form && 'values' in form ? form : undefined);
	let values = $derived(refused?.values ?? editing);
	let title = $derived(editing ? `Edit ${editing.name}` : `New ${list.one}`);
	const codes = [
		'tag_exists',
		...['id', 'name', 'description', 'icon', 'position'].map((f) => `invalid_${f}`)
	];
	const typeNames = (types: ProjectType[]) => types.map((type) => TYPES[type].many).join(', ') || 'All';
</script>

<Head title={tabs.find(([href]) => href === page.url.pathname)?.[1] ?? 'Lists'} />

<div class="stack">
	<header>
		<h1>Lists</h1>
		<p>{list.about}</p>
	</header>
	<Tabs label="Lists" {tabs} />

	<div class="split">
		<!-- First, so that it is not below a long list on a phone. On a wide screen it stands at the right. -->
		<section class="panel stack entry" id="entry" aria-labelledby="entry-title">
			<h2 id="entry-title">{title}</h2>
			{#key `${data.kind} ${editing?.id}`}
				<form
					method="POST"
					action="?/save"
					class="stack"
					{@attach enhance(submit(editing ? 'Saved' : 'Added', { reset: true }))}
				>
					<input type="hidden" name="was" value={editing?.id ?? ''} />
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
							{#each Object.entries(TYPES) as [type, { many }] (type)}
								<label class="choice">
									<input
										type="checkbox"
										name="types"
										value={type}
										checked={values?.types.includes(type as ProjectType)}
									/>{many}
								</label>
							{/each}
							<p class="muted">None chosen means all of them.</p>
						</fieldset>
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
					{#if editing}<p class="muted">Projects and files that use it follow a new id by themselves.</p>{/if}
					<Problem problem={refused?.problem} fields={codes} />
					<div class="row">
						<button class="primary">{editing ? 'Save' : 'Add'}</button>
						{#if editing}<a class="button" href={page.url.pathname}>Cancel</a>{/if}
					</div>
				</form>
			{/key}
		</section>

		<div class="stack">
			<Problem problem={form && 'removal' in form ? form.removal : undefined} />
			{#if data.items.length}
				<Parts items={data.items} name="page" label="Pages of the list">
					{#snippet children(shown)}
						<Table
							caption={tabs.find(([href]) => href === page.url.pathname)?.[1] ?? 'List'}
							columns={version
								? ['Version', 'Position', 'Change']
								: ['Name', 'Id', 'Offered for', 'Position', 'Change']}
							items={shown}
						>
							{#snippet row(tag)}
								<td><strong><Mark svg={tag.icon} />{tag.name}</strong></td>
								{#if !version}
									<td><code>{tag.id}</code></td>
									<td class="muted">{typeNames(tag.types)}</td>
								{/if}
								<td>{tag.position}</td>
								<td>
									<form
										method="POST"
										action="?/remove"
										class="row"
										{@attach enhance(submit(`${tag.name} deleted`))}
									>
										<a class="button" href="?edit={encodeURIComponent(tag.id)}#entry">
											Edit<span class="visually-hidden"> {tag.name}</span>
										</a>
										<button
											class="quiet"
											name="id"
											value={tag.id}
											data-tip="Delete"
											data-confirm="Delete {tag.name}? {list.gone}"
											data-action="Delete"
										>
											<Icon name="trash" /><span class="visually-hidden">Delete {tag.name}</span>
										</button>
									</form>
								</td>
							{/snippet}
						</Table>
					{/snippet}
				</Parts>
			{:else}
				<EmptyState title="The list is empty"><p>Add the first {list.one} with the form.</p></EmptyState>
			{/if}
		</div>
	</div>
</div>

<style>
	header p {
		margin-top: 0.35rem;
	}
	.entry {
		scroll-margin-top: 5.5rem;
	}
	fieldset p {
		font-size: var(--small);
	}
	textarea[name='icon'] {
		max-height: 12rem;
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: var(--small);
		overflow-wrap: anywhere;
	}
	strong {
		vertical-align: middle;
		display: inline-flex;
		align-items: center;
		gap: 0.6rem;
		font-weight: 500;
	}
	td .row {
		flex-wrap: nowrap;
	}
	@container (min-width: 60rem) {
		.entry {
			grid-column: 2;
			grid-row: 1;
		}
	}
</style>
