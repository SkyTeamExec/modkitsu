<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import OrganizationFields from '#lib/components/OrganizationFields.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Select from '#lib/components/Select.svelte';
	import Table from '#lib/components/Table.svelte';
	import Upload from '#lib/components/Upload.svelte';
	import { ROLES, TYPES } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';
	import { poll } from '#lib/poll.ts';

	let { data, form } = $props();
	let o = $derived(data.organization);
	let owner = $derived(data.role === 'owner');
	const roles = Object.entries(ROLES).map(([value, label]) => ({ value, label }));
	let details = $derived(form && 'details' in form ? form.details : undefined);
	let invite = $derived(form && 'invite' in form ? form.invite : undefined);
	// Catalog hears of an upload a moment after it is complete.
	let sent = $state('');
	let waiting = $derived(!!sent && sent !== o.sha512);
	$effect(() => {
		if (waiting) return poll(1500);
	});
</script>

<Head title="Manage {o.name}" />

<div class="stack">
	<header>
		<ProjectIcon icon={data.icon} type="organization" />
		<div>
			<h1>{o.name}</h1>
			<p class="muted">Organization</p>
		</div>
		<div class="row">
			<a class="button" href="/organizations"><Icon name="left" />Your organizations</a>
			<a class="button" href="/organizations/{o.slug}"><Icon name="open" />View page</a>
		</div>
	</header>

	{#if data.role}
		<div class="split">
			<div class="stack">
				<section class="panel stack">
					<h2>Projects</h2>
					{#if data.projects.length}
						<ul>
							{#each data.projects as p (p.id)}
								<li>
									<ProjectIcon icon={p.icon} type={p.type} />
									<div>
										<a class="title" href="/dashboard/{p.slug}">{p.title}</a>
										<p class="muted">{TYPES[p.type].one}</p>
									</div>
									<form
										method="POST"
										action="?/take"
										{@attach enhance(submit(`${p.title} stands alone again`))}
									>
										<button
											name="project"
											value={p.id}
											data-confirm="Take {p.title} out of {o.name}? The members lose their roles in it."
											data-action="Take out"
										>
											Take out<span class="visually-hidden"> {p.title}</span>
										</button>
									</form>
								</li>
							{/each}
						</ul>
					{:else}
						<p class="muted">No projects yet.</p>
					{/if}
					{#if data.free.length}
						<form
							method="POST"
							action="?/bring"
							class="stack"
							{@attach enhance(submit('The project belongs to the organization'))}
						>
							<Field
								label="Bring in a project"
								hint="You must own it. The owners of the organization own it from then on; revenue shares stay as they are."
							>
								{#snippet control(attrs)}
									<Select
										name="project"
										label="Bring in a project"
										value={data.free[0]!.value}
										options={data.free}
										{...attrs}
									/>
								{/snippet}
							</Field>
							<div><button>Bring in</button></div>
						</form>
					{/if}
					<Problem problem={form && 'projects' in form ? form.projects : undefined} />
				</section>

				{#if owner}
					<section class="panel stack">
						<h2>Members</h2>
						<p class="muted">Everybody has the same role in all projects of the organization.</p>
						<!-- Its buttons are in the table, where Enter in a field must not press them. -->
						<form
							method="POST"
							action="?/remove"
							id="remove"
							{@attach enhance(submit('Removed from the organization'))}
						></form>
						<form method="POST" action="?/roles" class="stack" {@attach enhance(submit('Roles saved'))}>
							<Table caption="Members" columns={['Member', 'Role', 'Remove']} items={data.members}>
								{#snippet row(m)}
									<td>
										{m.name}
										{#if !m.accepted}<Badge tone="warn">Invited</Badge>{/if}
									</td>
									<td>
										<Select name="role-{m.id}" value={m.role} label="Role of {m.name}" options={roles} />
									</td>
									<td>
										{#if data.members.length > 1}
											<button
												form="remove"
												name="user"
												value={m.id}
												data-confirm="Remove {m.name} from the organization? They lose their role in its projects."
												data-action="Remove"
											>
												Remove<span class="visually-hidden"> {m.name}</span>
											</button>
										{/if}
									</td>
								{/snippet}
							</Table>
							<Problem problem={form && 'members' in form ? form.members : undefined} />
							<div><button class="primary">Save roles</button></div>
						</form>
					</section>
				{/if}
			</div>

			<div class="stack">
				<section class="panel stack">
					<h2>Details</h2>
					<form method="POST" action="?/details" class="stack" {@attach enhance(submit('Details saved'))}>
						<OrganizationFields values={details?.values ?? o} problem={details?.problem} />
						<Problem problem={details?.problem} fields={['invalid_name', 'invalid_summary']} />
						<div><button class="primary">Save details</button></div>
					</form>
				</section>
				<section class="panel stack">
					<h2>Picture</h2>
					<p role="status" class={{ 'visually-hidden': !waiting }}>{waiting ? 'Adding the picture' : ''}</p>
					<Upload
						label="New picture"
						hint="PNG, JPEG or WebP, up to 5 MiB. It is cut to a square."
						accept="image/png,image/jpeg,image/webp"
						fields={{}}
						onuploaded={(sha512) => (sent = sha512)}
					/>
				</section>
				{#if owner}
					<section class="panel stack">
						<h2>Invite somebody</h2>
						<p class="muted">They join once they accept, on their page of organizations.</p>
						<form
							method="POST"
							action="?/invite"
							class="stack"
							{@attach enhance(submit('Invitation sent', { reset: true }))}
						>
							<Field label="User name" error={at(invite?.problem, 'no_user')}>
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
							<Field label="Role">
								{#snippet control(attrs)}
									<Select
										name="role"
										label="Role"
										value={invite?.values.role ?? 'uploader'}
										options={roles}
										{...attrs}
									/>
								{/snippet}
							</Field>
							<Problem problem={invite?.problem} fields={['no_user']} />
							<div><button>Send invitation</button></div>
						</form>
					</section>
				{/if}
			</div>
		</div>
	{/if}

	{#if owner || data.moderates}
		<section class="panel stack">
			<h2>Dissolve the organization</h2>
			<p>
				Its page disappears and its members lose their roles through it. The projects stay with their own
				teams; one without a team goes to an owner of the organization.
			</p>
			<form method="POST" action="?/dissolve" {@attach enhance(submit('Organization dissolved'))}>
				<button
					class="danger"
					data-confirm="Dissolve {o.name}? This cannot be undone."
					data-action="Dissolve"
				>
					Dissolve {o.name}
				</button>
			</form>
			<Problem problem={form && 'dissolve' in form ? form.dissolve : undefined} />
		</section>
	{/if}
</div>

<style>
	header {
		--size: 4.5rem;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1rem 1.25rem;
		overflow-wrap: anywhere;
	}
	header > div:first-of-type {
		flex: 1;
		min-width: 12rem;
	}
	#remove {
		display: none;
	}
	section.stack {
		gap: 1rem;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.9rem;
		padding: 0.75rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li > div {
		flex: 1 1 10rem;
	}
	td :global([role='combobox']) {
		min-width: 15rem;
	}
</style>
