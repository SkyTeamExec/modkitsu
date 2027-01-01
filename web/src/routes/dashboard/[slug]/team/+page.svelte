<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Stepper from '#lib/components/Stepper.svelte';
	import Select from '#lib/components/Select.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Table from '#lib/components/Table.svelte';
	import { ROLES } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	const roles = Object.entries(ROLES).map(([value, label]) => ({ value, label }));
	let add = $derived(form && 'add' in form ? form.add : undefined);
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	// What is typed now; starts over whenever the saved team changes.
	let shares = $derived(Object.fromEntries(data.members.map((m) => [m.id, m.share_bps])));
	let total = $derived(Object.values(shares).reduce((sum, share) => sum + share, 0) / 100);
</script>

<Head title="Team of {data.project.title}" />

<section class="stack panel">
	<h2>Team</h2>
	<p class="muted narrow">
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
				<td class="role" data-label="Role">
					<Select name="role-{m.id}" value={m.role} label="Role of {m.name}" options={roles} />
				</td>
				<td data-label="Share in %">
					<Stepper
						name="share-{m.id}"
						max={100}
						readonly={!m.accepted}
						label="Share of {m.name} in percent"
						value={m.share_bps / 100}
						onnumber={(n) => (shares = { ...shares, [m.id]: Math.round((n || 0) * 100) })}
					/>
				</td>
				<td class="remove">
					{#if data.members.length > 1}
						<button
							class="danger"
							form="remove"
							name="user"
							value={m.id}
							data-confirm="Remove {m.name} from the team? They lose access to its drafts."
							data-action="Remove"
						>
							Remove<span class="visually-hidden"> {m.name}</span>
						</button>
					{/if}
				</td>
			{/snippet}
		</Table>
		<Problem {problem} />
		<div class="row foot">
			<p class={['needs-js', total !== 100 && 'error']}>
				Total {total}%{total === 100 ? '' : ', but it must be 100%'}
			</p>
			<button class="primary">Save team</button>
		</div>
	</form>
</section>

<section class="panel invite">
	<div class="stack">
		<h2>Invite somebody</h2>
		<p>
			They join once they accept, on their dashboard, and can have a share from then on. Check the name: a
			member can see your drafts.
		</p>
	</div>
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
				<Select name="role" label="Role" value={add?.values.role ?? 'uploader'} options={roles} {...attrs} />
			{/snippet}
		</Field>
		<Problem problem={add?.problem} fields={['no_user']} />
		<div><button>Send invitation</button></div>
	</form>
</section>

<section class="panel invite">
	<div class="stack">
		<h2>Organization</h2>
		<p>
			Everybody in the organization gets their role there in this project too, and its owners own the project.
			Shares stay with the team above.
		</p>
	</div>
	<div class="stack">
		{#if data.project.organization}
			{let o = $derived(data.project.organization)}
			<p>This project belongs to <a href="/organizations/{o.slug}">{o.name}</a>.</p>
			<form method="POST" action="?/part" {@attach enhance(submit('The project stands alone again'))}>
				<button
					class="danger"
					data-confirm="Take this project out of {o.name}? Its members lose their roles in it."
					data-action="Take out"
				>
					Take out of {o.name}
				</button>
			</form>
		{:else if data.organizations.length}
			<form
				method="POST"
				action="?/join"
				class="stack"
				{@attach enhance(submit('The project belongs to the organization'))}
			>
				<Field label="Organization">
					{#snippet control(attrs)}
						<Select
							name="organization"
							label="Organization"
							value={data.organizations[0]!.value}
							options={data.organizations}
							{...attrs}
						/>
					{/snippet}
				</Field>
				<div>
					<button
						data-confirm="Bring this project into the organization? Its owners will own the project."
						data-action="Bring in"
					>
						Bring into the organization
					</button>
				</div>
			</form>
		{:else}
			<p class="muted">You are not an owner or maintainer of an organization.</p>
			<div><a class="button" href="/organizations">Organizations</a></div>
		{/if}
		<Problem problem={form && 'organization' in form ? form.organization : undefined} />
	</div>
</section>

<style>
	#remove {
		display: none;
	}
	.foot {
		justify-content: space-between;
	}
	.foot button {
		margin-inline-start: auto;
	}
	.invite {
		display: grid;
		gap: 1.5rem 3rem;
	}
	.invite .stack {
		gap: 1rem;
	}
	.role {
		grid-column: 1 / -1;
	}
	.remove {
		align-self: end;
		justify-self: end;
	}
	/* The table is the container. */
	@container (min-width: 40rem) {
		.role :global([role='combobox']) {
			min-width: 15rem;
		}
	}
	@container (min-width: 56rem) {
		.invite {
			grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr);
		}
	}
</style>
