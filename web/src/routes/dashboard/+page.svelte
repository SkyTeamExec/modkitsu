<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatCount, formatDate, ROLES, TYPES, VISIBILITIES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
</script>

<svelte:head><title>Your projects | ModKitsu</title></svelte:head>

<div class="stack">
	<div class="row head">
		<h1>Your projects</h1>
		{#if data.projects.length}<a class="button primary" href="/dashboard/new">
				<Icon name="plus" />New project
			</a>{/if}
	</div>
	<Problem problem={form?.problem} />
	{#if data.invitations.length}
		<section class="stack panel" aria-labelledby="invitations">
			<h2 id="invitations">Invitations</h2>
			{#each data.invitations as i (i.project_id)}
				<form method="POST" class="row invitation" {@attach enhance(submit())}>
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
		<ul class="projects">
			{#each data.projects as p (p.id)}
				<li>
					<ProjectIcon icon={p.icon} type={p.type} />
					<div class="name">
						<h2><a href="/dashboard/{p.slug}">{p.title}</a></h2>
						<p class="muted">{TYPES[p.type].one}</p>
					</div>
					<Badge tone={VISIBILITIES[p.visibility]!.tone}>{VISIBILITIES[p.visibility]!.label}</Badge>
					<dl>
						<div>
							<dt>Downloads</dt>
							<dd>{formatCount(p.downloads)}</dd>
						</div>
						<div>
							<dt>Updated</dt>
							<dd><time datetime={p.updated_at}>{formatDate(p.updated_at)}</time></dd>
						</div>
					</dl>
					<Icon name="right" />
				</li>
			{/each}
		</ul>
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
	.invitation p {
		flex: 1 1 16rem;
	}
	.projects {
		padding: 0.4rem;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--surface);
		list-style: none;
	}
	li {
		--size: 3.25rem;
		position: relative;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 0.5rem 1rem;
		padding: 0.75rem;
		border-radius: 0.9rem;
		overflow-wrap: anywhere;
	}
	li:hover {
		background: var(--hover);
	}
	li > :global(span:not(.project-icon)) {
		justify-self: start;
	}
	li > :global(svg) {
		display: none;
		color: var(--ink-2);
	}
	h2 {
		font-size: 1.0625rem;
		font-weight: 600;
		letter-spacing: 0;
	}
	h2 a {
		color: inherit;
		text-decoration: none;
	}
	/* The whole row leads there. */
	h2 a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: 0.9rem;
	}
	h2 a:focus-visible {
		outline: none;
	}
	h2 a:focus-visible::after {
		outline: var(--focus);
		outline-offset: -2px;
	}
	.name p,
	dt {
		font-size: var(--small);
	}
	dl {
		display: flex;
		flex-wrap: wrap;
		grid-column: 2 / -1;
		gap: 0 1rem;
		white-space: nowrap;
	}
	dl div {
		display: flex;
		gap: 0.4rem;
		font-size: var(--small);
	}
	dt {
		color: var(--ink-2);
	}
	@container (min-width: 48rem) {
		li {
			grid-template-columns: auto minmax(0, 1fr) 6rem auto auto;
		}
		li > :global(svg) {
			display: block;
		}
		dl {
			grid-column: auto;
		}
		dl div {
			display: block;
			width: 6.5rem;
			font-size: 1rem;
		}
	}
</style>
