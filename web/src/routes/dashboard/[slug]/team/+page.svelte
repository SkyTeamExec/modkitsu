<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { ROLES } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	let add = $derived(form && 'add' in form ? form.add : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	// What is typed now; starts over whenever the saved team changes.
	let shares = $derived(Object.fromEntries(data.members.map((m) => [m.id, m.share_bps])));
	let total = $derived(Object.values(shares).reduce((sum, share) => sum + share, 0) / 100);
</script>

<svelte:head><title>Team of {data.project.title} | ModKitsu</title></svelte:head>

<section class="stack">
	<h2>Team</h2>
	<p class="narrow">
		Shares say how the project's future earnings are divided. They must add up to 100%. When somebody leaves,
		their share goes to an owner.
	</p>
	<!-- Its buttons are in the table, where Enter in a field must not press them. -->
	<form method="POST" action="?/remove" id="remove" {@attach enhance(submit('Removed from the team'))}></form>
	<form method="POST" action="?/save" class="stack" {@attach enhance(submit('Team saved'))}>
		<Table caption="Team" columns={['Member', 'Role', 'Share in %', 'Remove']} items={data.members}>
			{#snippet row(m)}
				<td>
					{m.name}
					{#if !m.accepted}<Badge tone="warn">Invited</Badge>{/if}
				</td>
				<td>
					<select name="role-{m.id}" value={m.role} aria-label="Role of {m.name}">
						{#each Object.entries(ROLES) as [role, text] (role)}<option value={role}>{text}</option>{/each}
					</select>
				</td>
				<td>
					<input
						type="number"
						name="share-{m.id}"
						min="0"
						max="100"
						step="0.01"
						required
						readonly={!m.accepted}
						inputmode="decimal"
						aria-label="Share of {m.name} in percent"
						value={m.share_bps / 100}
						oninput={(e) =>
							(shares = { ...shares, [m.id]: Math.round((e.currentTarget.valueAsNumber || 0) * 100) })}
					/>
				</td>
				<td>
					{#if data.members.length > 1}
						<button form="remove" name="user" value={m.id}>
							Remove<span class="visually-hidden"> {m.name}</span>
						</button>
					{/if}
				</td>
			{/snippet}
		</Table>
		<p class={['needs-js', total !== 100 && 'error']}>
			Total {total}%{total === 100 ? '' : ', but it must be 100%'}
		</p>
		<Problem {problem} />
		<div><button class="primary">Save team</button></div>
	</form>
</section>

<section class="stack narrow">
	<h2>Invite somebody</h2>
	<p>
		They join once they accept, on their dashboard, and can have a share from then on. Check the name: a
		member can see your drafts.
	</p>
	<form
		method="POST"
		action="?/add"
		class="stack"
		{@attach enhance(submit('Invitation sent', { reset: true }))}
	>
		<Field label="User name" error={at(add?.problem, 'no_user')}>
			{#snippet control(attrs)}
				<input
					name="username"
					required
					autocomplete="off"
					autocapitalize="none"
					spellcheck="false"
					value={add?.values.username ?? ''}
					{...attrs}
				/>
			{/snippet}
		</Field>
		<Field label="Role">
			{#snippet control(attrs)}
				<select name="role" value={add?.values.role ?? 'uploader'} {...attrs}>
					{#each Object.entries(ROLES) as [role, text] (role)}<option value={role}>{text}</option>{/each}
				</select>
			{/snippet}
		</Field>
		<Problem problem={add?.problem} fields={['no_user']} />
		<div><button>Send invitation</button></div>
	</form>
</section>

<style>
	section + section {
		margin-top: 1.25rem;
	}
	#remove {
		display: none;
	}
	select {
		min-width: 15rem;
	}
	input[type='number'] {
		width: 7rem;
	}
</style>
