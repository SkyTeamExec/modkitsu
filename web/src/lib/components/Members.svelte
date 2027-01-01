<script lang="ts">
	// Who has a role on one server, or on a node and so on each of its servers.
	import Avatar from './Avatar.svelte';
	import Badge from './Badge.svelte';
	import Dialog from './Dialog.svelte';
	import EmptyState from './EmptyState.svelte';
	import Field from './Field.svelte';
	import Icon from './Icon.svelte';
	import Select from './Select.svelte';
	import TwoFactor from './TwoFactor.svelte';
	import { change, userOf } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { components } from '#lib/api/schema.d.ts';

	type Props = {
		title: string;
		lead: string;
		base: string;
		csrf: string;
		twoFactor: boolean;
		members: components['schemas']['serverMember'][];
		names: Record<string, string>;
		me?: string;
	};
	let { title, lead, base, csrf, twoFactor, members, names, me }: Props = $props();
	const ROLES: Record<string, { name: string; about: string }> = {
		player: { name: 'Player', about: 'Joins through the relay, and nothing else' },
		viewer: { name: 'Viewer', about: 'Reads the console and sees the usage' },
		operator: { name: 'Operator', about: 'Starts, stops, types commands and reads files' },
		admin: { name: 'Admin', about: 'Also changes files, settings and members' }
	};
	let inviting = $state(false);

	async function invite(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const user_id = await userOf(form.get('who'));
		if (user_id && (await change(csrf, 'POST', base, { user_id, role: form.get('role') }))) {
			inviting = false;
			toast('Invited. They accept it under Your servers.');
		}
	}
</script>

<section class="stack" aria-labelledby="members">
	<div class="row top">
		<div>
			<h2 id="members">{title}</h2>
			<p class="muted">{lead}</p>
		</div>
		{#if twoFactor}
			<button class="primary" onclick={() => (inviting = true)}><Icon name="plus" />Invite</button>
		{/if}
	</div>
	{#if !twoFactor}<TwoFactor />{/if}
	{#if members.length}
		<ul class="panel">
			{#each members as m (m.user_id)}
				{const name = $derived(names[m.user_id] ?? m.user_id)}
				<li>
					<Avatar {name} />
					<div class="who">
						<a class="title" href="/users/{name}">{name}</a>
						<span class="muted">{m.accepted_at ? ROLES[m.role]?.about : 'Has not accepted yet'}</span>
					</div>
					{#if twoFactor && m.user_id !== me}
						<div
							class="role"
							onchange={async (e) => {
								const role = (e.target as HTMLSelectElement).value;
								const { granted, revoked } = m;
								if (await change(csrf, 'PATCH', `${base}/${m.user_id}`, { role, granted, revoked }))
									toast(`${name} is now ${ROLES[role]?.name}`);
							}}
						>
							<Select
								name="role"
								label="Role of {name}"
								value={m.role}
								options={Object.entries(ROLES).map(([value, { name: label }]) => ({ value, label }))}
							/>
						</div>
					{:else}
						<Badge>{ROLES[m.role]?.name ?? m.role}</Badge>
					{/if}
					<button class="danger" onclick={() => change(csrf, 'DELETE', `${base}/${m.user_id}`)}>
						{m.user_id === me ? 'Leave' : 'Remove'}<span class="visually-hidden"> {name}</span>
					</button>
				</li>
			{/each}
		</ul>
	{:else}
		<EmptyState title="Only you have access">
			<p>Invite people by their ModKitsu name and choose what each of them may do.</p>
		</EmptyState>
	{/if}
</section>

<div class="small">
	<Dialog bind:open={inviting} title="Invite someone">
		{#if inviting}
			<form class="stack" onsubmit={invite}>
				<Field label="User name">
					{#snippet control(props)}
						<input name="who" required autocomplete="off" spellcheck="false" {...props} />
					{/snippet}
				</Field>
				<fieldset>
					<legend>What they may do</legend>
					{#each Object.entries(ROLES) as [value, role] (value)}
						<label>
							<input type="radio" name="role" {value} checked={value === 'player'} />
							<span><strong>{role.name}</strong> <span class="muted">{role.about}</span></span>
						</label>
					{/each}
				</fieldset>
				<div class="answers">
					<button type="button" onclick={() => (inviting = false)}>Cancel</button>
					<button class="primary">Invite</button>
				</div>
			</form>
		{/if}
	</Dialog>
</div>

<style>
	section {
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.top {
		justify-content: space-between;
	}
	ul {
		padding: 0.25rem 1rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem 0.9rem;
		padding: 0.75rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.who {
		display: grid;
		flex: 1;
		min-width: 10rem;
	}
	.who .muted {
		font-size: var(--small);
	}
	.role {
		width: 9rem;
	}
	.small {
		--dialog: 30rem;
	}
	legend {
		margin-bottom: 0.4rem;
		font-size: var(--small);
		font-weight: 500;
	}
	label {
		display: flex;
		gap: 0.75rem;
		padding: 0.6rem 0;
		cursor: pointer;
	}
	label strong,
	label .muted {
		display: block;
	}
	label strong {
		font-weight: 500;
	}
	label .muted {
		font-size: var(--small);
	}
</style>
