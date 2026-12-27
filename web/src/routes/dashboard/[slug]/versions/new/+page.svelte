<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Select from '#lib/components/Select.svelte';
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Picks from '#lib/components/Picks.svelte';
	import Suggest from '#lib/components/Suggest.svelte';
	import { SIDES } from '#lib/content.ts';
	import { findProjects } from '#lib/find.ts';
	import { offered } from '#lib/tags.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	let values = $derived(form?.values);
	let dependencies = $derived(values?.dependencies ?? [{ project: '', kind: 'required' }]);
	let loaders = $derived(
		offered(data.loaders, data.project.type).map(({ id, name, icon }) => ({ id, name, svg: icon }))
	);
	let badDependency = $derived(at(problem, 'invalid_dependency'));
	const options = (names: Record<string, string>) =>
		Object.entries(names).map(([value, label]) => ({ value, label }));
	const channels = options({ release: 'Release', beta: 'Beta', alpha: 'Alpha' });
	const sides = options(SIDES);
	const relations = options({
		required: 'Required',
		optional: 'Optional',
		embedded: 'Included in the file',
		incompatible: 'Does not work with'
	});
	const fields = ['version_number', 'loaders', 'game_versions', 'dependency', 'changelog'];
	const codes = [...fields.map((name) => `invalid_${name}`), 'version_exists'];
</script>

<Head title="New version of {data.project.title}" />

<section class="stack">
	<div>
		<h2>New version</h2>
		<p>You add the file in the next step. What you enter here cannot be changed afterwards.</p>
	</div>
	<form method="POST" action="?/create" class="stack" {@attach enhance(submit())}>
		<div class="panel stack">
			<Field
				label="Version number"
				hint="For example 1.4.0"
				error={at(problem, 'invalid_version_number', 'version_exists')}
			>
				{#snippet control(attrs)}
					<input
						name="version_number"
						maxlength="64"
						required
						autocomplete="off"
						value={values?.version_number ?? ''}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<div class="pair">
				<Field label="Channel">
					{#snippet control(attrs)}
						<Select
							name="channel"
							label="Channel"
							value={values?.channel ?? 'release'}
							options={channels}
							{...attrs}
						/>
					{/snippet}
				</Field>
				<Field label="Runs on">
					{#snippet control(attrs)}
						<Select name="side" label="Runs on" value={values?.side ?? 'both'} options={sides} {...attrs} />
					{/snippet}
				</Field>
			</div>
		</div>

		<div class="panel stack">
			<Picks
				name="loader"
				legend="Loaders"
				options={loaders}
				on={values?.loaders}
				keep={8}
				error={at(problem, 'invalid_loaders') && 'Choose at least one loader.'}
			/>
			<Picks
				name="game_version"
				legend="Minecraft versions"
				options={data.versions}
				on={values?.game_versions}
				keep={14}
				error={at(problem, 'invalid_game_versions') && 'Choose at least one version.'}
			/>
		</div>

		<fieldset
			class="panel stack"
			aria-describedby="dependencies-hint {badDependency ? 'dependencies-error' : ''}"
		>
			<legend>Other projects it needs or works with</legend>
			<p class="muted" id="dependencies-hint">Type a name and choose the project, or paste its link.</p>
			{#each dependencies as dependency, n (n)}
				<div class="pair">
					<Suggest
						name="dependency"
						label="Projects"
						find={findProjects}
						aria-label="Project {n + 1}"
						autocapitalize="none"
						spellcheck="false"
						value={dependency.project}
						aria-invalid={badDependency ? true : undefined}
					/>
					<Select
						name="dependency_kind"
						label="Relation to project {n + 1}"
						value={dependency.kind}
						options={relations}
					/>
				</div>
			{/each}
			{#if badDependency}<p class="error" id="dependencies-error">{badDependency}</p>{/if}
		</fieldset>

		<div class="panel">
			<Field label="What changed" hint="Markdown, images too" error={at(problem, 'invalid_changelog')}>
				{#snippet control(attrs)}
					<textarea name="changelog_md" rows="8" value={values?.changelog_md ?? ''} {...attrs}></textarea>
				{/snippet}
			</Field>
		</div>
		<Problem {problem} fields={codes} />
		<!-- In this order, because Enter in a field presses the first button. -->
		<div class="row">
			<button class="primary">Continue to the file</button>
			<button formaction="?/more" formnovalidate>Add another project</button>
		</div>
	</form>
</section>

<style>
	form {
		gap: 1rem;
	}
	.pair {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 0.75rem;
	}
	legend {
		margin-bottom: 0.5rem;
	}
	/* In a panel the name of a group is not part of its border. */
	fieldset.panel legend {
		float: inline-start;
		width: 100%;
		margin-bottom: 0;
	}
</style>
