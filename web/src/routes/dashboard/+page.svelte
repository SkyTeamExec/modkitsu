<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Band from '#lib/components/Band.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Parts from '#lib/components/Parts.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { formatCount, formatDate, formatMoney, ROLES, TYPES, VISIBILITIES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import { NOTICES } from '#lib/notices.ts';

	let { data, form } = $props();
</script>

<Head title="Your projects" />

<div class="stack">
	<div class="row head">
		<h1>Your projects</h1>
		{#if data.projects.length}
			<div class="row">
				{#if data.modrinth}<a class="button" href="/dashboard/modrinth">Copy from Modrinth</a>{/if}
				<a class="button primary" href="/dashboard/new"><Icon name="plus" />New project</a>
			</div>
		{/if}
	</div>
	<Problem problem={form?.problem} />
	{#if data.invitations.length}
		<section class="stack panel" aria-labelledby="invitations">
			<h2 id="invitations">Invitations</h2>
			<Parts items={data.invitations} name="invitations" size={5} label="Pages of invitations">
				{#snippet children(shown)}
					{#each shown as i (i.project_id)}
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
				{/snippet}
			</Parts>
		</section>
	{/if}
	<div class="split">
		<div class="stack">
			{#if data.projects.length}
				<ul class="projects">
					{#each data.projects as p (p.id)}
						<li>
							<Band picture={p.icon} />
							<ProjectIcon icon={p.icon} type={p.type} />
							<Badge tone={VISIBILITIES[p.visibility]!.tone}>{VISIBILITIES[p.visibility]!.label}</Badge>
							<div>
								<h2><a href="/dashboard/{p.slug}">{p.title}</a></h2>
								<p class="muted">{TYPES[p.type].one}</p>
							</div>
							<dl>
								<div>
									<dt><Icon name="download" /><span class="visually-hidden">Downloads</span></dt>
									<dd>{formatCount(p.downloads)}</dd>
								</div>
								<div>
									<dt><Icon name="calendar" /><span class="visually-hidden">Updated</span></dt>
									<dd><time datetime={p.updated_at}>{formatDate(p.updated_at)}</time></dd>
								</div>
							</dl>
						</li>
					{/each}
				</ul>
			{:else}
				<EmptyState title="You have no projects yet">
					<p>
						Create one, upload a version, and it appears on ModKitsu once it has passed the scan and review.
					</p>
					<a class="button primary" href="/dashboard/new">New project</a>
					{#if data.modrinth}<a class="button" href="/dashboard/modrinth">Copy from Modrinth</a>{/if}
				</EmptyState>
			{/if}
			<Pages next={data.next} />
		</div>
		<aside class="stack" aria-label="Around your projects">
			{#if data.inbox}
				<section class="panel">
					<div class="row head">
						<h2>Inbox</h2>
						{#if data.inbox.unread}<Badge tone="warn">{data.inbox.unread} unread</Badge>{/if}
					</div>
					{#if data.inbox.items.length}
						<ul>
							{#each data.inbox.items as n (n.id)}
								<li class={{ unread: !n.read }}>
									<Icon name={NOTICES[n.kind].icon} />
									<a href={n.link}>{n.message}</a>
								</li>
							{/each}
						</ul>
					{:else}
						<p class="muted">Nothing yet. Comments and decisions about your projects appear here.</p>
					{/if}
					<a class="button" href="/notifications">Open inbox</a>
				</section>
			{/if}
			<section class="panel">
				<div class="row head">
					<h2>Organizations</h2>
					{#if data.invited}<Badge tone="warn">
							{data.invited}
							{data.invited === 1 ? 'invitation' : 'invitations'}
						</Badge>{/if}
				</div>
				{#if data.organizations.length}
					<ul>
						{#each data.organizations as o (o.slug)}
							<li><Icon name="organization" /><a href="/organizations/{o.slug}">{o.name}</a></li>
						{/each}
					</ul>
				{:else}
					<p class="muted">Keep the projects of a group together.</p>
				{/if}
				<a class="button" href="/organizations">{data.invited ? 'See invitations' : 'Open organizations'}</a>
			</section>
			{#if data.balance !== null}
				<section class="panel">
					<h2>Balance</h2>
					<p class="sum">{formatMoney(data.balance)}</p>
					<a class="button" href="/revenue">See revenue</a>
				</section>
			{/if}
		</aside>
	</div>
</div>

<style>
	.head {
		justify-content: space-between;
	}
	.invitation p {
		flex: 1 1 16rem;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	.projects {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(17rem, 100%), 1fr));
		gap: 1rem;
	}
	.projects li {
		--size: 4.5rem;
		--band: 5rem;
		position: relative;
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		align-content: space-between;
		gap: 0.75rem;
		padding: 0 1.1rem 1rem;
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
		overflow-wrap: anywhere;
		transition: border-color 0.15s;
	}
	.projects li:hover {
		border-color: var(--line-strong);
	}
	.projects li > :global(.project-icon) {
		position: relative;
		margin-top: calc(var(--band) - 2.5rem);
		border: 0;
		border-radius: 0.8rem;
		outline: 4px solid var(--surface);
	}
	/* Beside the icon, under the band. */
	.projects li > :global(.project-icon + span) {
		align-self: end;
	}
	.projects li > :is(div:not([aria-hidden]), dl) {
		grid-column: 1 / -1;
	}
	h2 {
		font-size: 1.125rem;
		font-weight: 500;
		letter-spacing: -0.01em;
	}
	h2 a {
		color: inherit;
		text-decoration: none;
	}
	/* The whole card leads there. */
	h2 a::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: 1.1rem;
	}
	h2 a:focus-visible {
		outline: none;
	}
	h2 a:focus-visible::after {
		outline: var(--focus);
		outline-offset: -3px;
	}
	dl {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0.25rem 1rem;
		font-size: var(--small);
	}
	dl div {
		display: flex;
		align-items: center;
		gap: 0.4rem;
	}
	dt {
		display: flex;
		color: var(--ink-2);
	}
	.projects p {
		font-size: var(--small);
	}
	aside section {
		display: grid;
		justify-items: start;
		gap: 1rem;
		padding: 1.25rem;
	}
	aside :is(.head, ul) {
		width: 100%;
	}
	aside li {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		gap: 0.7rem;
		padding: 0.6rem 0;
		color: var(--ink-2);
	}
	aside li + li {
		border-top: 1px solid var(--line);
	}
	aside li > :global(svg) {
		margin-top: 0.25rem;
	}
	aside li a {
		color: inherit;
		text-decoration: none;
	}
	aside li a:hover {
		color: var(--link);
	}
	.unread a {
		color: var(--ink);
		font-weight: 500;
	}
	.sum {
		font-size: 1.75rem;
		font-weight: 600;
		line-height: 1.2;
	}
</style>
