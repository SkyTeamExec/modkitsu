<script lang="ts">
	import Select from '#lib/components/Select.svelte';
	import { enhance } from '$app/forms';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { GAME_VERSIONS, LOADERS, loaderName, SIDES } from '#lib/content.ts';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	let problem = $derived(form && 'problem' in form ? form.problem : undefined);
	let values = $derived(form?.values);
	let dependencies = $derived(values?.dependencies ?? [{ project: '', kind: 'required' }]);
	let badLoaders = $derived(at(problem, 'invalid_loaders'));
	let badVersions = $derived(at(problem, 'invalid_game_versions'));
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

<svelte:head><title>New version of {data.project.title} | ModKitsu</title></svelte:head>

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
			<fieldset aria-describedby={badLoaders && 'loaders-error'}>
				<legend>Loaders</legend>
				<div class="choices">
					{#each LOADERS as loader (loader)}
						<label class="choice">
							<input
								type="checkbox"
								name="loader"
								value={loader}
								checked={values?.loaders.includes(loader)}
								aria-invalid={badLoaders ? true : undefined}
							/>
							{loaderName(loader)}
						</label>
					{/each}
				</div>
				{#if badLoaders}<p class="error" id="loaders-error">Choose at least one.</p>{/if}
			</fieldset>

			<fieldset aria-describedby={badVersions && 'versions-error'}>
				<legend>Minecraft versions</legend>
				<div class="choices">
					{#each GAME_VERSIONS as version (version)}
						<label class="choice">
							<input
								type="checkbox"
								name="game_version"
								value={version}
								checked={values?.game_versions.includes(version)}
								aria-invalid={badVersions ? true : undefined}
							/>
							{version}
						</label>
					{/each}
				</div>
				{#if badVersions}<p class="error" id="versions-error">
						Choose or write at least one valid version.
					</p>{/if}
			</fieldset>
			<Field label="Other Minecraft versions" hint="Separate them with commas, for example 1.20.2, 24w14a">
				{#snippet control(attrs)}
					<input name="other_versions" autocomplete="off" value={values?.other_versions ?? ''} {...attrs} />
				{/snippet}
			</Field>
		</div>

		<fieldset
			class="panel stack"
			aria-describedby="dependencies-hint {badDependency ? 'dependencies-error' : ''}"
		>
			<legend>Other projects it needs or works with</legend>
			<p class="muted" id="dependencies-hint">
				The address of a project here, such as deep-caves, or its link.
			</p>
			{#each dependencies as dependency, n (n)}
				<div class="pair">
					<input
						name="dependency"
						aria-label="Project {n + 1}"
						autocomplete="off"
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
			<Field label="What changed" hint="Markdown" error={at(problem, 'invalid_changelog')}>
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
	.choices {
		grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr));
		gap: 0.5rem;
	}
	.choices .choice {
		min-height: 2.75rem;
		padding: 0 0.8rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		cursor: pointer;
	}
	.choices .choice:hover {
		background: var(--hover);
	}
	.choices .choice:has(:checked) {
		border-color: var(--accent);
	}
	.choices + .error {
		margin-top: 0.5rem;
	}
</style>
