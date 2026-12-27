<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	export type CardOption = { value: string; label: string; icon: IconName; about: string };
</script>

<script lang="ts">
	import Icon from './Icon.svelte';
	// One of a few choices that need a sentence each.
	let {
		name,
		legend,
		options,
		value
	}: { name: string; legend: string; options: CardOption[]; value: string } = $props();
</script>

<fieldset>
	<legend>{legend}</legend>
	{#each options as { value: own, label, icon, about } (own)}
		<label>
			<input type="radio" {name} value={own} checked={own === value} />
			<Icon name={icon} />
			<span><strong>{label}</strong> <span class="muted">{about}</span></span>
		</label>
	{/each}
</fieldset>

<style>
	fieldset {
		display: grid;
		gap: 0.4rem;
	}
	legend {
		margin-bottom: 0.4rem;
	}
	label {
		display: grid;
		grid-template-columns: auto auto minmax(0, 1fr);
		align-items: center;
		gap: 0.8rem;
		padding: 0.6rem 0.9rem;
		border: 1px solid var(--line);
		border-radius: 0.7rem;
		cursor: pointer;
	}
	label:has(:checked) {
		border-color: var(--line-strong);
		background: var(--hover);
	}
	strong {
		display: block;
		font-weight: 500;
	}
	.muted {
		font-size: var(--small);
	}
</style>
