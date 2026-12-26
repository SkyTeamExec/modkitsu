<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Problem from '#lib/components/Problem.svelte';
	import ProjectFields from '#lib/components/ProjectFields.svelte';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	const fields = ['title', 'summary', 'license', 'body'].map((name) => `invalid_${name}`);
	const choices = [
		['draft', 'Draft', 'Only the team sees it.'],
		['unlisted', 'Unlisted', 'Anyone with the link sees it. It is not in search.'],
		['public', 'Public', 'Everybody sees it, and it is in search.']
	];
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
