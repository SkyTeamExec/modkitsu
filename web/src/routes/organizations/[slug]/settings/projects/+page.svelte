<script lang="ts">
	import { enhance } from '$app/forms';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Select from '#lib/components/Select.svelte';
	import { submit, takes } from '#lib/form.ts';

	let { data, form } = $props();
	let o = $derived(data.organization);
	let refused = $derived(form && 'bring' in form ? form.bring : undefined);
	// Without scripts the address opens it, and a refused form.
	let open = $derived((data.bringing || !!refused) && !!data.free.length);
</script>

<Head title="Projects of {o.name}" />

{#snippet bring()}
	<a class="button" href="?do=bring" onclick={(e) => takes(e) && (open = true)}> Bring in a project </a>
{/snippet}

{#snippet make()}
	<a class="button primary" href="/dashboard/new?organization={o.slug}"><Icon name="plus" />New project</a>
{/snippet}

<div class="stack">
	<div class="row head">
		<h2>Projects</h2>
		{#if data.projects.length}
			<div class="row">
				{#if data.free.length}{@render bring()}{/if}
				{@render make()}
			</div>
		{/if}
	</div>
	<Problem problem={form && 'take' in form ? form.take : undefined} />
	{#if data.projects.length}
		<ProjectList items={data.projects} cards manage>
			{#snippet action(p)}
				<form method="POST" action="?/take" {@attach enhance(submit(`${p.title} stands alone again`))}>
					<button
						class="danger"
						name="project"
						value={p.id}
						data-confirm="Take {p.title} out of {o.name}? The members lose their roles in it."
						data-action="Take out"
					>
						Take out<span class="visually-hidden"> {p.title}</span>
					</button>
				</form>
			{/snippet}
		</ProjectList>
	{:else}
		<EmptyState title="No projects yet">
			<p>Everybody in {o.name} gets their role in each of its projects.</p>
			{@render make()}
			{#if data.free.length}{@render bring()}{/if}
		</EmptyState>
	{/if}

	<Dialog bind:open title="Bring in a project">
		<form
			method="POST"
			action="?/bring"
			class="stack"
			{@attach enhance(submit('The project belongs to the organization'))}
		>
			<p>You must own it. The owners of {o.name} own it from then on; revenue shares stay as they are.</p>
			<Field label="Project">
				{#snippet control(attrs)}
					<Select
						name="project"
						label="Project"
						value={data.free[0]?.value ?? ''}
						options={data.free}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Problem problem={refused} />
			<div class="answers">
				<a
					class="button"
					href="/organizations/{o.slug}/settings/projects"
					onclick={(e) => takes(e) && (open = false)}
				>
					Cancel
				</a>
				<button class="primary">Bring in</button>
			</div>
		</form>
	</Dialog>
</div>

<style>
	.stack {
		--dialog: 32rem;
	}
	.head {
		justify-content: space-between;
	}
</style>
