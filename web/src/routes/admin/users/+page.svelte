<script lang="ts">
	import { enhance } from '$app/forms';
	import Avatar from '#lib/components/Avatar.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Cards, { type CardOption } from '#lib/components/Cards.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProviderMark from '#lib/components/ProviderMark.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatAgo, formatDate } from '#lib/content.ts';
	import { submit, takes } from '#lib/form.ts';
	import { providerName } from '#lib/providers.ts';

	let { data, form } = $props();
	const roles: CardOption[] = [
		{
			value: 'user',
			label: 'User',
			icon: 'person',
			about: 'Publishes projects, follows, comments and collects.'
		},
		{
			value: 'creator',
			label: 'Creator',
			icon: 'mod',
			about: 'The same rights as a user, for somebody known for their work.'
		},
		{
			value: 'moderator',
			label: 'Moderator',
			icon: 'moderation',
			about: 'Also decides about projects, reports and appeals. Needs two-factor.'
		},
		{
			value: 'admin',
			label: 'Administrator',
			icon: 'settings',
			about: 'Also changes roles, lists, seasons and share rates, and records withdrawals. Needs two-factor.'
		}
	];
	const tones = { user: 'neutral', creator: 'neutral', moderator: 'warn', admin: 'bad' } as const;
	const roleName = (role: string) => roles.find(({ value }) => value === role)!.label;
	let chosen = $derived(data.people.find((p) => p.id === (form?.id ?? data.asked)));
	let open = $derived(!!chosen);
	let problem = $derived(form?.problem);
</script>

<Head title="People" />

<div class="stack">
	<div>
		<h1>People</h1>
		<p>Everybody with an account, and what they may do.</p>
	</div>
	<form class="find" role="search">
		<input
			type="search"
			name="q"
			value={data.q}
			maxlength="64"
			aria-label="User name begins with"
			placeholder="User name begins with"
		/>
		<button>Search</button>
	</form>
	{#if data.people.length}
		<Table
			caption="People"
			columns={['Person', 'Role', 'Signs in with', 'Two-factor', 'Last sign-in', 'Joined', 'Change']}
			items={data.people}
		>
			{#snippet row(person)}
				<td>
					<div class="person">
						<Avatar name={person.display_name || person.username} src={person.avatar_url} />
						<div>
							<a href="/users/{person.username}">{person.display_name || person.username}</a>
							{#if person.display_name}<p class="muted">{person.username}</p>{/if}
						</div>
					</div>
				</td>
				<td data-label="Role"><Badge tone={tones[person.role]}>{roleName(person.role)}</Badge></td>
				<td data-label="Signs in with">
					<ul>
						{#each person.providers as provider (provider)}
							<li data-tip={providerName(provider)}>
								<ProviderMark of={provider} /><span class="visually-hidden">{providerName(provider)}</span>
							</li>
						{:else}<li class="muted">Nothing linked</li>{/each}
					</ul>
				</td>
				<td class={{ muted: !person.mfa }} data-label="Two-factor">{person.mfa ? 'On' : 'Off'}</td>
				<td data-label="Last sign-in">
					{#if person.last_sign_in}
						<time datetime={person.last_sign_in} title={formatDate(person.last_sign_in)}>
							{formatAgo(person.last_sign_in)}
						</time>
					{:else}<span class="muted">Not signed in now</span>{/if}
				</td>
				<td data-label="Joined"><time datetime={person.created_at}>{formatDate(person.created_at)}</time></td>
				<td data-label="Change">
					{#if person.username === data.me}<span class="muted">This is you</span>
					{:else}
						<a
							class="button"
							href="?{new URLSearchParams({ ...(data.q && { q: data.q }), role: person.id })}"
							onclick={(e) => {
								if (!takes(e)) return;
								problem = undefined;
								chosen = person;
								open = true;
							}}
						>
							<Icon name="edit" />Role<span class="visually-hidden"> of {person.username}</span>
						</a>
					{/if}
				</td>
			{/snippet}
		</Table>
	{:else}
		<EmptyState title="Nobody has such a name">
			<p>The search looks at how a user name begins.</p>
			<a class="button" href="/admin/users">Show everybody</a>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</div>

<Dialog bind:open title={chosen ? `Role of ${chosen.username}` : 'Role'}>
	{#if chosen}
		{#key chosen.id}
			<form
				method="POST"
				action="?/role"
				class="stack"
				{@attach enhance(submit(`Role of ${chosen.username} saved`))}
			>
				<input type="hidden" name="id" value={chosen.id} />
				<input type="hidden" name="q" value={data.q} />
				<Cards name="role" legend="What {chosen.username} may do" options={roles} value={chosen.role} />
				<Problem {problem} />
				<div class="answers">
					<a class="button" href="/admin/users" onclick={(e) => takes(e) && (open = false)}>Cancel</a>
					<button class="primary">Save role</button>
				</div>
			</form>
		{/key}
	{/if}
</Dialog>

<style>
	.find {
		display: flex;
		gap: 0.5rem;
		max-width: 28rem;
	}
	.person,
	ul {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.person p {
		font-size: var(--small);
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
	}
	li :global(svg) {
		width: 1.25rem;
		height: 1.25rem;
	}
	.stack ~ :global(dialog) {
		--dialog: 34rem;
	}
</style>
