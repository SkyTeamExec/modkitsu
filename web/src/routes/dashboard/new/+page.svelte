<script lang="ts">
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectFields from '#lib/components/ProjectFields.svelte';
	import { TYPES } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { form } = $props();
	const fields = ['type', 'slug', 'title', 'summary', 'license', 'body'].map((name) => `invalid_${name}`);
</script>

<svelte:head><title>New project | ModKitsu</title></svelte:head>

<div class="stack narrow">
	<h1>New project</h1>
	<p>
		Only your team sees the project until you make it public, which works once a version has passed the scan
		and review. Read the <a href="/legal/content-rules">content rules</a> first.
	</p>
	<form method="POST" class="stack" {@attach enhance(submit('Project created'))}>
		<Field label="Type" hint="Cannot be changed later" error={at(form?.problem, 'invalid_type')}>
			{#snippet control(attrs)}
				<select name="type" required value={form?.values.type ?? 'mod'} {...attrs}>
					{#each Object.entries(TYPES) as [type, { one }] (type)}<option value={type}>{one}</option>{/each}
				</select>
			{/snippet}
		</Field>
		<Field
			label="Address"
			hint="The end of the page's link: 3 to 64 small letters, digits and hyphens. Cannot be changed later."
			error={at(form?.problem, 'invalid_slug', 'slug_taken')}
		>
			{#snippet control(attrs)}
				<input
					name="slug"
					minlength="3"
					maxlength="64"
					pattern="[a-z0-9\-]+"
					title="Small letters, digits and hyphens"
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
		<Problem problem={form?.problem} fields={[...fields, 'slug_taken']} />
		<div><button class="primary">Create project</button></div>
	</form>
</div>
