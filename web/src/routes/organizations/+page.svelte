<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import { atLeast, ROLES } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	const roleName = (role: keyof typeof ROLES) => ROLES[role].split(':')[0]!;
</script>

<Head title="Your organizations" />

<div class="stack">
	<div class="row head">
		<h1>Your organizations</h1>
		{#if data.organizations.length}<a class="button primary" href="/organizations/new">
				<Icon name="plus" />New organization
			</a>{/if}
	</div>
	<Problem problem={form?.problem} />
	{#if data.invitations.length}
		<section class="stack panel" aria-labelledby="invitations">
			<h2 id="invitations">Invitations</h2>
			{#each data.invitations as o (o.id)}
				<form method="POST" class="row invitation" {@attach enhance(submit())}>
					<input type="hidden" name="id" value={o.id} />
					<p>
						<a class="title" href="/organizations/{o.slug}">{o.name}</a> invites you as {roleName(
							o.role
						).toLowerCase()}.
					</p>
					<button class="primary" formaction="?/accept">
						Accept<span class="visually-hidden"> {o.name}</span>
					</button>
					<button class="danger" formaction="?/leave">
						Decline<span class="visually-hidden"> {o.name}</span>
					</button>
				</form>
			{/each}
		</section>
	{/if}
	{#if data.organizations.length}
		<ul>
			{#each data.organizations as o (o.id)}
				<li>
					<ProjectIcon icon={o.icon} type="organization" />
					<div>
						<h2><a class="title" href="/organizations/{o.slug}">{o.name}</a></h2>
						<p class="muted">{roleName(o.role)}</p>
					</div>
					<div class="row">
						{#if atLeast(o.role, 'maintainer')}
							<a class="button" href="/organizations/{o.slug}/settings">
								<Icon name="settings" />Manage<span class="visually-hidden"> {o.name}</span>
							</a>
						{/if}
						<form method="POST" action="?/leave" {@attach enhance(submit(`You left ${o.name}`))}>
							<button
								class="danger"
								name="id"
								value={o.id}
								data-confirm="Leave {o.name}? You lose your role in its projects."
								data-action="Leave"
							>
								Leave<span class="visually-hidden"> {o.name}</span>
							</button>
						</form>
					</div>
				</li>
			{/each}
		</ul>
	{:else}
		<EmptyState title="You are in no organization">
			<p>
				An organization keeps the projects of a group together. Everybody in it has the same role in all of
				its projects, so you set a team up once.
			</p>
			<a class="button primary" href="/organizations/new">New organization</a>
		</EmptyState>
	{/if}
</div>

<style>
	.head {
		justify-content: space-between;
	}
	.invitation p {
		flex: 1 1 16rem;
	}
	ul {
		display: grid;
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1rem;
		padding: 1.1rem 1.25rem;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
		overflow-wrap: anywhere;
	}
	li > div:first-of-type {
		flex: 1 1 12rem;
	}
	h2 {
		font-size: 1.125rem;
	}
</style>
