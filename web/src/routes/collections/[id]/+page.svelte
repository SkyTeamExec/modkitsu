<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import Avatar from '#lib/components/Avatar.svelte';
	import CollectionForm from '#lib/components/CollectionForm.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Pill from '#lib/components/Pill.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import { projectCount, SEEN } from '#lib/collections.ts';
	import { formatAgo } from '#lib/content.ts';
	import { submit, takes } from '#lib/form.ts';

	let { data, form } = $props();
	let c = $derived(data.collection);
	let refused = $derived(form && 'values' in form ? form : undefined);
	let open = $derived(data.editing || !!refused);
</script>

<Head
	title={c.name}
	about={c.description ||
		`${projectCount(c.projects)} for Minecraft that ${data.owner?.name ?? 'somebody'} put together.`}
	index={c.visibility === 'public' && c.projects > 0}
/>

<div class="stack">
	<header class="panel">
		<span class="mark"><Icon name="bookmark" /></span>
		<div class="what">
			<h1>{c.name}</h1>
			{#if c.description}<p>{c.description}</p>{/if}
			<div class="row facts">
				{#if data.owner}
					<a class="title" href="/users/{data.owner.username}">
						<Avatar name={data.owner.name} src={data.owner.avatar_url} />{data.owner.name}
					</a>
				{/if}
				<Pill>{projectCount(c.projects)}</Pill>
				{#if data.own}<Pill><Icon name={SEEN[c.visibility].icon} />{SEEN[c.visibility].label}</Pill>{/if}
				<span class="muted">Changed <time datetime={c.updated_at}>{formatAgo(c.updated_at)}</time></span>
			</div>
		</div>
		<div class="row actions">
			{#if c.visibility !== 'private'}
				<Copy text={page.url.origin + page.url.pathname} what="Link" label="Copy link" />
			{/if}
			{#if data.own}
				<a class="button" href="?edit" onclick={(e) => takes(e) && (open = true)}>
					<Icon name={c.visibility === 'private' ? 'open' : 'edit'} />{c.visibility === 'private'
						? 'Edit or share'
						: 'Edit'}
				</a>
			{/if}
			{#if data.removes}
				<form method="POST" action="?/remove" {@attach enhance(submit('Collection deleted'))}>
					<button
						class="quiet danger"
						data-tip="Delete"
						data-confirm="Delete {c.name}? The projects in it stay where they are."
						data-action="Delete"
					>
						<Icon name="trash" /><span class="visually-hidden">Delete {c.name}</span>
					</button>
				</form>
			{/if}
		</div>
	</header>
	<Problem problem={form && 'refused' in form ? form.refused : undefined} />

	{#snippet drop(item: { id: string; title: string })}
		<form method="POST" action="?/drop" {@attach enhance(submit(`${item.title} taken out`))}>
			<button class="quiet danger" name="project_id" value={item.id} data-tip="Take out">
				<Icon name="close" /><span class="visually-hidden">Take out {item.title}</span>
			</button>
		</form>
	{/snippet}
	{#if data.projects.length}
		<h2 class="visually-hidden">Projects</h2>
		<ProjectList items={data.projects} action={data.own ? drop : undefined} />
	{/if}
	{#if data.missing}
		<p class="muted">
			{data.missing === 1 ? 'One project' : `${data.missing} projects`} cannot be shown: hidden, deleted, or not
			loading right now.
		</p>
	{:else if !data.projects.length}
		<EmptyState title="Nothing in it yet">
			{#if data.own}
				<p>Press the bookmark on a project to put it in here.</p>
				<a class="button primary" href="/search">Explore projects</a>
			{:else}<p>{data.owner?.name ?? 'The owner'} has not added a project.</p>{/if}
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</div>

{#if data.own}
	<Dialog bind:open title="Edit collection">
		<CollectionForm
			action="?/save"
			values={refused?.values ?? c}
			problem={refused?.problem}
			done="Collection saved"
			cancel="/collections/{c.id}"
			oncancel={(e) => takes(e) && (open = false)}
			editing
		/>
	</Dialog>
{/if}

<style>
	header {
		--face: 1.75rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		gap: 1rem 1.25rem;
	}
	.mark {
		display: grid;
		place-items: center;
		width: 4.5rem;
		height: 4.5rem;
		border-radius: 1rem;
		background: var(--marker);
		font-size: 2rem;
	}
	.what {
		display: grid;
		gap: 0.6rem;
	}
	.what p {
		max-width: 46rem;
		color: var(--ink-2);
	}
	.title {
		display: inline-flex;
		align-items: center;
		gap: 0.5rem;
	}
	.actions {
		grid-column: 1 / -1;
	}
	@container (min-width: 50rem) {
		header {
			grid-template-columns: auto minmax(0, 1fr) auto;
		}
		.actions {
			grid-column: auto;
			align-self: start;
		}
	}
</style>
