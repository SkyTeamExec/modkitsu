<script lang="ts">
	import { at } from '#lib/form.ts';
	import Field from './Field.svelte';
	let {
		values,
		problem
	}: { values?: { name: string; summary: string }; problem?: { code: string; detail: string } } = $props();
</script>

<Field label="Name" error={at(problem, 'invalid_name')}>
	{#snippet control(attrs)}
		<input name="name" maxlength="64" required value={values?.name ?? ''} {...attrs} />
	{/snippet}
</Field>
<Field label="Summary" hint="One or two sentences about the group" error={at(problem, 'invalid_summary')}>
	{#snippet control(attrs)}
		<input name="summary" maxlength="300" value={values?.summary ?? ''} {...attrs} />
	{/snippet}
</Field>
