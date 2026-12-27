<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Select from '#lib/components/Select.svelte';
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectFields from '#lib/components/ProjectFields.svelte';
	import { TYPES } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	const slugProblems = ['invalid_slug', 'slug_taken', 'slug_at_modrinth'];
	const fields = ['type', 'slug', 'title', 'summary', 'license', 'body'].map((name) => `invalid_${name}`);
</script>

<Head title="New project" />

<div class="stack">
	<h1>New project</h1>
	<div class="split">
		<form method="POST" class="stack panel" {@attach enhance(submit('Project created'))}>
			{#if data.organizations.length}
				<Field
					label="Belongs to"
					hint="In an organization its members get their role in the project, and its owners own it."
				>
					{#snippet control(attrs)}
						<Select
							name="organization"
							label="Belongs to"
							value={form?.values.organization ?? data.organization}
							options={[{ value: '', label: 'Only you' }, ...data.organizations]}
							{...attrs}
						/>
					{/snippet}
				</Field>
			{/if}
			<Field label="Type" hint="Cannot be changed later" error={at(form?.problem, 'invalid_type')}>
				{#snippet control(attrs)}
					<Select
						name="type"
						label="Type"
						value={form?.values.type ?? 'mod'}
						options={Object.entries(TYPES).map(([value, { one }]) => ({ value, label: one }))}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Field
				label="Address"
				hint="The end of the page's link: 3 to 64 small letters, digits and hyphens. Cannot be changed later."
				error={at(form?.problem, ...slugProblems)}
			>
				{#snippet control(attrs)}
					<input
						name="slug"
						minlength="3"
						maxlength="64"
						pattern="[a-z0-9\-]+"
						title="small letters, digits and hyphens"
						required
						autocomplete="off"
						autocapitalize="none"
						spellcheck="false"
						placeholder="deep-caves"
						value={form?.values.slug ?? ''}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<ProjectFields values={form?.values} problem={form?.problem} />
			<Problem problem={form?.problem} fields={[...fields, ...slugProblems]} />
			{#if form?.problem.code === 'slug_at_modrinth'}
				<p><a href="/dashboard/modrinth">Copy your project from Modrinth</a> to use the same address here.</p>
			{/if}
			<div><button class="primary">Create project</button></div>
		</form>
		<aside class="panel" aria-labelledby="next">
			<h2 id="next">What happens next</h2>
			<ol>
				<li>Only your team sees the new project.</li>
				<li>You add a version with its file and submit it.</li>
				<li>Once the file is scanned, a moderator reviews the project and tries the version.</li>
				<li>After the approval the project is public. Later versions need only the scan.</li>
			</ol>
			<p>Read the <a href="/legal/content-rules">content rules</a> first.</p>
		</aside>
	</div>
</div>

<style>
	aside {
		display: grid;
		gap: 0.9rem;
	}
	ol {
		display: grid;
		gap: 0.6rem;
		padding-inline-start: 1.25rem;
	}
</style>
