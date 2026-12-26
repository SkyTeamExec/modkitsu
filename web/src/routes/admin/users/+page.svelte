<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Avatar from '#lib/components/Avatar.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Select from '#lib/components/Select.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	const roles = [
		{ value: 'user', label: 'User' },
		{ value: 'creator', label: 'Creator' },
		{ value: 'moderator', label: 'Moderator' },
		{ value: 'admin', label: 'Administrator' }
	];
</script>

<Head title="People" />

<div class="stack">
	<div>
		<h1>People</h1>
		<p>
			Moderators decide about versions, reports and appeals. Administrators also set roles and share rates.
		</p>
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
	<Problem problem={form?.problem} />
	{#if data.people.length}
		<Table caption="People" columns={['Person', 'Joined', 'Role']} items={data.people}>
			{#snippet row(person)}
				<td>
					<div class="person">
						<Avatar name={person.display_name || person.username} src={person.avatar_url} />
						<div>
							<a href="/users/{person.username}">{person.username}</a>
							{#if person.display_name}<p class="muted">{person.display_name}</p>{/if}
						</div>
					</div>
				</td>
				<td><time datetime={person.created_at}>{formatDate(person.created_at)}</time></td>
				<td>
					{#if person.username === data.me}Administrator (you)
					{:else}
						<form method="POST" class="row" {@attach enhance(submit(`Role of ${person.username} saved`))}>
							<input type="hidden" name="id" value={person.id} />
							<Select name="role" label="Role of {person.username}" value={person.role} options={roles} />
							<button data-confirm="Change the role of {person.username}?" data-action="Change role">
								Save<span class="visually-hidden"> the role of {person.username}</span>
							</button>
						</form>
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

<style>
	.find {
		display: flex;
		gap: 0.5rem;
		max-width: 28rem;
	}
	.person {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	td .row {
		flex-wrap: nowrap;
	}
	td .row > :global(div) {
		min-width: 10.5rem;
	}
</style>
