<script lang="ts">
	// Who has a role on one server, or on a node and so on each of its servers.
	import Field from './Field.svelte';
	import TwoFactor from './TwoFactor.svelte';
	import { change } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';
	import type { components } from '#lib/api/schema.d.ts';

	type Props = {
		base: string;
		csrf: string;
		twoFactor: boolean;
		members: components['schemas']['serverMember'][];
		names: Record<string, string>;
		me?: string;
	};
	let { base, csrf, twoFactor, members, names, me }: Props = $props();
	const ROLES = {
		viewer: 'Viewer: reads the console',
		operator: 'Operator: starts, stops, types commands, reads files',
		admin: 'Admin: also changes files, settings and members'
	};

	async function invite(e: SubmitEvent) {
		e.preventDefault();
		const form = e.currentTarget as HTMLFormElement;
		const data = new FormData(form);
		const found = await fetch(`/v1/users/${encodeURIComponent(String(data.get('who')).trim())}`);
		if (!found.ok) return toast('There is nobody with this user name.');
		const { id } = await found.json();
		if (await change(csrf, 'POST', base, { user_id: id, role: data.get('role') })) form.reset();
	}
</script>

{#if !twoFactor}
	<TwoFactor />
{:else}
	<form class="stack panel" onsubmit={invite}>
		<Field label="User name">
			{#snippet control(props)}<input name="who" required autocomplete="off" {...props} />{/snippet}
		</Field>
		<Field label="Role">
			{#snippet control(props)}
				<select name="role" {...props}>
					{#each Object.entries(ROLES) as [value, label] (value)}<option {value}>{label}</option>{/each}
				</select>
			{/snippet}
		</Field>
		<div class="row"><button class="primary">Invite</button></div>
	</form>
{/if}

<ul class="stack">
	{#each members as m (m.user_id)}
		<li class="row panel">
			<span class="who">
				<a href="/users/{names[m.user_id]}">{names[m.user_id]}</a>{#if !m.accepted_at}<span class="muted">
						invited
					</span>{/if}
			</span>
			{#if twoFactor && m.user_id !== me}
				<select
					aria-label="Role of {names[m.user_id]}"
					value={m.role}
					onchange={(e) =>
						change(csrf, 'PATCH', `${base}/${m.user_id}`, {
							role: e.currentTarget.value,
							granted: m.granted,
							revoked: m.revoked
						})}
				>
					{#each Object.keys(ROLES) as role (role)}<option>{role}</option>{/each}
				</select>
			{:else}
				<span>{m.role}</span>
			{/if}
			<button onclick={() => change(csrf, 'DELETE', `${base}/${m.user_id}`)}>
				{m.user_id === me ? 'Leave' : 'Remove'}<span class="visually-hidden"> {names[m.user_id]}</span>
			</button>
		</li>
	{:else}
		<li class="muted">Only the owner has access.</li>
	{/each}
</ul>

<style>
	ul {
		padding: 0;
		list-style: none;
	}
	.who {
		flex: 1;
	}
	select {
		width: auto;
	}
</style>
