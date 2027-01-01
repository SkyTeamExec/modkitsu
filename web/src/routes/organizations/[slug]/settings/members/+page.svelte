<script lang="ts">
	import { enhance } from '$app/forms';
	import Avatar from '#lib/components/Avatar.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Cards, { type CardOption } from '#lib/components/Cards.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { ROLES } from '#lib/content.ts';
	import { at, submit, takes } from '#lib/form.ts';

	let { data, form } = $props();
	let o = $derived(data.organization);
	const roles: CardOption[] = [
		{ value: 'viewer', label: 'Viewer', icon: 'person', about: 'Sees the drafts of its projects.' },
		{ value: 'uploader', label: 'Uploader', icon: 'upload', about: 'Also adds versions.' },
		{ value: 'maintainer', label: 'Maintainer', icon: 'edit', about: 'Also edits the pages.' },
		{
			...{ value: 'owner', label: 'Owner', icon: 'people' },
			about: 'Also manages the members, and owns every project in it.'
		}
	];
	const roleName = (role: keyof typeof ROLES) => ROLES[role].split(':')[0]!;
	let invite = $derived(form && 'invite' in form ? form.invite : undefined);
	let refused = $derived(form && 'role' in form ? form.role : undefined);
	// Without scripts the address opens them, and a refused form.
	let chosen = $derived(data.members.find((m) => m.id === (refused?.user ?? data.asked)));
	let changing = $derived(!!chosen);
	let inviting = $derived(data.inviting || !!invite);
</script>

<Head title="Members of {o.name}" />

{#snippet cancel(close: () => void)}
	<a class="button" href="/organizations/{o.slug}/settings/members" onclick={(e) => takes(e) && close()}>
		Cancel
	</a>
{/snippet}

<div class="stack">
	<div class="row head">
		<div>
			<h2>Members</h2>
			<p class="muted">Everybody has the same role in all projects of the organization.</p>
		</div>
		<a class="button primary" href="?do=invite" onclick={(e) => takes(e) && (inviting = true)}>
			<Icon name="plus" />Invite somebody
		</a>
	</div>
	<Problem problem={form && 'remove' in form ? form.remove : undefined} />
	<ul class="panel">
		{#each data.members as m (m.id)}
			<li>
				<Avatar name={m.name} src={m.avatar_url} />
				<div class="who">
					<p>
						{m.name}
						{#if !m.accepted}<Badge tone="warn">Invited</Badge>{/if}
					</p>
					<p class="muted">{roleName(m.role)}</p>
				</div>
				<div class="row">
					<a
						class="button"
						href="?role={m.id}"
						onclick={(e) => {
							if (!takes(e)) return;
							chosen = m;
							changing = true;
						}}
					>
						<Icon name="edit" />Role<span class="visually-hidden"> of {m.name}</span>
					</a>
					{#if data.members.length > 1}
						<form method="POST" action="?/remove" {@attach enhance(submit('Removed from the organization'))}>
							<button
								class="danger"
								name="user"
								value={m.id}
								data-confirm="Remove {m.name} from the organization? They lose their role in its projects."
								data-action="Remove"
							>
								Remove<span class="visually-hidden"> {m.name}</span>
							</button>
						</form>
					{/if}
				</div>
			</li>
		{/each}
	</ul>

	<Dialog bind:open={changing} title={chosen ? `Role of ${chosen.name}` : 'Role'}>
		{#if chosen}
			{#key chosen.id}
				<form
					method="POST"
					action="?/role"
					class="stack"
					{@attach enhance(submit(`Role of ${chosen.name} saved`))}
				>
					<input type="hidden" name="user" value={chosen.id} />
					<Cards name="role" legend="What {chosen.name} may do" options={roles} value={chosen.role} />
					<Problem problem={refused?.user === chosen.id ? refused.problem : undefined} />
					<div class="answers">
						{@render cancel(() => (changing = false))}
						<button class="primary">Save role</button>
					</div>
				</form>
			{/key}
		{/if}
	</Dialog>

	<Dialog bind:open={inviting} title="Invite somebody">
		<form
			method="POST"
			action="?/invite"
			class="stack"
			{@attach enhance(submit('Invitation sent', { reset: true }))}
		>
			<Field
				label="User name"
				hint="They join once they accept, on their page of organizations."
				error={at(invite?.problem, 'no_user')}
			>
				{#snippet control(attrs)}
					<input
						name="username"
						required
						autocomplete="off"
						autocapitalize="none"
						spellcheck="false"
						value={invite?.values.username ?? ''}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Cards
				name="role"
				legend="What they may do"
				options={roles}
				value={invite?.values.role ?? 'uploader'}
			/>
			<Problem problem={invite?.problem} fields={['no_user']} />
			<div class="answers">
				{@render cancel(() => (inviting = false))}
				<button class="primary">Send invitation</button>
			</div>
		</form>
	</Dialog>
</div>

<style>
	.stack {
		--dialog: 34rem;
	}
	.head {
		justify-content: space-between;
	}
	ul {
		padding-block: 0.5rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1rem;
		padding: 0.9rem 0;
		overflow-wrap: anywhere;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.who {
		flex: 1 1 10rem;
	}
	.who p:first-child {
		font-weight: 500;
	}
</style>
