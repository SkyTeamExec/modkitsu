<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Copy from '#lib/components/Copy.svelte';
	import Field from '#lib/components/Field.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectFields from '#lib/components/ProjectFields.svelte';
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

		{#if data.role === 'owner'}
			<section class="stack panel">
				<h2>Delete project</h2>
				{#if data.project.visibility === 'hidden'}
					<p>Moderators have blocked this project, so it cannot be deleted. You can appeal the decision.</p>
				{:else}
					<p>
						Its page, versions, files and pictures are gone for everybody, also for projects that need it.
						This cannot be undone. The address becomes free for others.
					</p>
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
							<button class="danger" data-confirm="Delete {data.project.title} for good?">
								Delete project
							</button>
						</div>
					</form>
				{/if}
			</section>
		{/if}
	</div>
</div>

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
