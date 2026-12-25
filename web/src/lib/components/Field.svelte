<script lang="ts">
	import type { Snippet } from 'svelte';
	type Control = { id: string; 'aria-describedby'?: string; 'aria-invalid'?: true };
	let {
		label,
		hint,
		error,
		control
	}: { label: string; hint?: string; error?: string; control: Snippet<[Control]> } = $props();
	const id = $props.id();
	let describedby = $derived([hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(' '));
</script>

<!-- Spread the snippet's argument on the input: <input name="code" {...control} />. -->
<div>
	<label for={id}>{label}</label>
	{@render control({
		id,
		...(describedby && { 'aria-describedby': describedby }),
		...(error && { 'aria-invalid': true })
	})}
	{#if hint}<p id="{id}-hint" class="hint">{hint}</p>{/if}
	{#if error}<p id="{id}-error" class="error">{error}</p>{/if}
</div>

<style>
	div {
		display: grid;
		align-content: start;
		gap: 0.3rem;
		min-width: 0;
	}
	label {
		font-size: var(--small);
		font-weight: 500;
	}
	p {
		font-size: var(--small);
	}
	.hint {
		color: var(--ink-2);
	}
	.error {
		color: var(--bad);
	}
</style>
