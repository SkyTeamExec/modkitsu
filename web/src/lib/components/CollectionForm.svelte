<script lang="ts">
	import { enhance } from '$app/forms';
	import { SEEN } from '#lib/collections.ts';
	import { at, submit } from '#lib/form.ts';
	import Cards from './Cards.svelte';
	import Field from './Field.svelte';
	import Problem from './Problem.svelte';
	// Makes a collection, or changes the one in `values`.
	type Values = { name: string; description: string; visibility: string };
	type Props = {
		action: string;
		values?: Values;
		problem?: { code: string; detail: string };
		done: string;
		cancel: string;
		oncancel: (e: MouseEvent) => void;
		editing?: boolean;
	};
	let { action, values, problem, done, cancel, oncancel, editing = false }: Props = $props();
	const seen = Object.entries(SEEN).map(([value, about]) => ({ value, ...about }));
</script>

<form method="POST" {action} class="stack" {@attach enhance(submit(done))}>
	<Field label="Name" error={at(problem, 'invalid_name')}>
		{#snippet control(attrs)}
			<input name="name" required maxlength="64" autocomplete="off" value={values?.name ?? ''} {...attrs} />
		{/snippet}
	</Field>
	<Field
		label="Description"
		hint="What belongs in it, or who it is for."
		error={at(problem, 'invalid_description')}
	>
		{#snippet control(attrs)}
			<textarea name="description" maxlength="300" rows="3" {...attrs}>{values?.description ?? ''}</textarea>
		{/snippet}
	</Field>
	<Cards name="visibility" legend="Who can see it" options={seen} value={values?.visibility ?? 'private'} />
	<Problem {problem} fields={['invalid_name', 'invalid_description']} />
	<div class="answers">
		<a class="button" href={cancel} onclick={oncancel}>Cancel</a>
		<button class="primary">{editing ? 'Save' : 'Create collection'}</button>
	</div>
</form>
