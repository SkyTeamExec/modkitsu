<script lang="ts">
	import { at } from '#lib/form.ts';
	import Field from './Field.svelte';
	let {
		label,
		hint,
		value = $bindable(''),
		required = true,
		problem
	}: {
		label: string;
		hint?: string;
		value?: string;
		required?: boolean;
		problem?: { code: string; detail: string };
	} = $props();
</script>

<Field {label} {hint} error={at(problem, 'invalid_reason')}>
	{#snippet control(attrs)}
		<textarea name="reason" maxlength="2000" {required} bind:value {...attrs}></textarea>
	{/snippet}
</Field>
