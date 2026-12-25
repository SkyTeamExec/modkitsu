<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate, ROLES, TYPES, VISIBILITIES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
</script>

<svelte:head><title>Your projects | ModKitsu</title></svelte:head>

<div class="stack">
	<div class="row head">
		<h1>Your projects</h1>
		{#if data.projects.length}<a class="button primary" href="/dashboard/new">New project</a>{/if}
	</div>
	<Problem problem={form?.problem} />
	{#if data.invitations.length}
		<section class="stack panel" aria-labelledby="invitations">
			<h2 id="invitations">Invitations</h2>
			{#each data.invitations as i (i.project_id)}
				<form method="POST" class="row" {@attach enhance(submit())}>
					<input type="hidden" name="project" value={i.project_id} />
					<p>
						<strong>{i.title}</strong> invites you as {ROLES[i.role].split(':')[0]!.toLowerCase()}.
					</p>
					<button class="primary" formaction="?/accept">
						Accept<span class="visually-hidden"> {i.title}</span>
					</button>
					<button formaction="?/decline">Decline<span class="visually-hidden"> {i.title}</span></button>
				</form>
			{/each}
		</section>
	{/if}
	{#if data.projects.length}
		<Table
			caption="Your projects"
			columns={['Project', 'Type', 'Visibility', 'Updated']}
			items={data.projects}
		>
			{#snippet row(p)}
				<td>
					<div class="project">
						<ProjectIcon icon={p.icon} type={p.type} />
						<a href="/dashboard/{p.slug}">{p.title}</a>
					</div>
				</td>
				<td>{TYPES[p.type].one}</td>
				<td><Badge tone={VISIBILITIES[p.visibility]!.tone}>{VISIBILITIES[p.visibility]!.label}</Badge></td>
				<td><time datetime={p.updated_at}>{formatDate(p.updated_at)}</time></td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="You have no projects yet">
			<p>Create one, upload a version, and it appears on ModKitsu once it has passed the scan and review.</p>
			<a class="button primary" href="/dashboard/new">New project</a>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</div>

<style>
	.head {
		justify-content: space-between;
	}
	.project {
		--size: 2.25rem;
		display: flex;
		align-items: center;
		gap: 0.75rem;
		min-width: 12rem;
		overflow-wrap: anywhere;
	}
</style>
