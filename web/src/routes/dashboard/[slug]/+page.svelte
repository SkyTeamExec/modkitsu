<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Copy from '#lib/components/Copy.svelte';
	import Danger from '#lib/components/Danger.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectFields from '#lib/components/ProjectFields.svelte';
	import Standing from '#lib/components/Standing.svelte';
	import { at, submit } from '#lib/form.ts';

	let { data, form } = $props();
	const fields = ['title', 'summary', 'license', 'body'].map((name) => `invalid_${name}`);
	const choices = [
		['draft', 'Draft', 'Only the team sees it.'],
		['unlisted', 'Unlisted', 'Anyone with the link sees it. It is not in search.'],
		['public', 'Public', 'Everybody sees it, and it is in search.']
	];
	let removal = $derived(form && 'removal' in form ? form.removal : undefined);
	let saved = $derived(form && 'values' in form ? form : undefined);
</script>

<Head title="Details of {data.project.title}" />

<Standing project={data.project} {data} {form} />

<div class="split">
	<section class="stack panel">
		<h2>Details</h2>
		<form method="POST" action="?/save" class="stack" {@attach enhance(submit('Details saved'))}>
			<ProjectFields values={saved?.values ?? data.project} problem={saved?.problem} />
			<Problem problem={saved?.problem} {fields} />
			<div><button class="primary">Save details</button></div>
		</form>
	</section>

	<div class="stack">
		<section class="stack panel">
			<h2>Who can see it</h2>
			{#if data.project.visibility === 'hidden'}
				<p>Moderators have hidden this project, so its visibility cannot be changed.</p>
			{:else}
				<form method="POST" action="?/visibility" class="stack" {@attach enhance(submit('Visibility saved'))}>
					<fieldset>
						<legend class="visually-hidden">Visibility</legend>
						{#each choices as [value, label, text] (value)}
							<label class="choice">
								<input type="radio" name="visibility" {value} checked={data.project.visibility === value} />
								<span><strong>{label}</strong> <span class="muted">{text}</span></span>
							</label>
						{/each}
					</fieldset>
					<Problem problem={form && 'refused' in form ? form.refused : undefined} />
					<div><button>Save visibility</button></div>
				</form>
			{/if}
		</section>

		<section class="stack panel">
			<h2>Project ID</h2>
			<p class="muted">For the API and tools. It never changes.</p>
			<p><code>{data.project.id}</code></p>
			<div><Copy text={data.project.id} what="ID" label="Copy ID" /></div>
		</section>
	</div>
</div>

{#if data.role === 'owner' && data.project.visibility === 'hidden'}
	<section class="stack panel">
		<h2>Delete project</h2>
		<p>Moderators have blocked this project, so it cannot be deleted. You can appeal the decision.</p>
	</section>
{:else if data.role === 'owner'}
	<Danger
		title="Delete project"
		lead="This cannot be undone."
		points={[
			'Its page, versions, files and pictures are gone for everybody.',
			'Projects that need it lose it too.',
			'The address becomes free for others.'
		]}
	>
		<form method="POST" action="?/remove" class="stack" {@attach enhance(submit('Project deleted'))}>
			<Field label="Write {data.project.slug} to confirm" error={at(removal, 'unconfirmed')}>
				{#snippet control(attrs)}
					<input
						name="slug"
						required
						autocomplete="off"
						autocapitalize="none"
						spellcheck="false"
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Problem problem={removal} fields={['unconfirmed']} />
			<div>
				<button
					class="destroy"
					data-confirm="Delete {data.project.title} for good?"
					data-action="Delete project"
				>
					<Icon name="trash" />Delete project
				</button>
			</div>
		</form>
	</Danger>
{/if}

<style>
	fieldset {
		display: grid;
		gap: 0.9rem;
	}
	.choice {
		align-items: start;
	}
	.choice strong {
		display: block;
	}
</style>
