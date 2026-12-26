<script lang="ts">
	import Icon from './Icon.svelte';
	// A number with buttons to go up and down by one. The field itself takes any decimal.
	type Props = {
		name: string;
		label: string;
		value: number;
		min?: number;
		max: number;
		readonly?: boolean;
		onnumber?: (n: number) => void;
	};
	let { name, label, value, min = 0, max, readonly = false, onnumber }: Props = $props();
	let input: HTMLInputElement;
	function step(by: number) {
		const now = Number.isNaN(input.valueAsNumber) ? min : input.valueAsNumber;
		input.value = String(Math.min(max, Math.max(min, now + by)));
		input.dispatchEvent(new Event('input', { bubbles: true }));
	}
</script>

<div>
	{#if !readonly}
		<button type="button" class="needs-js quiet" aria-label="Less: {label}" onclick={() => step(-1)}>
			<Icon name="minus" />
		</button>
	{/if}
	<input
		type="number"
		{name}
		{min}
		{max}
		step="0.01"
		required
		{readonly}
		inputmode="decimal"
		aria-label={label}
		{value}
		bind:this={input}
		oninput={(e) => onnumber?.(e.currentTarget.valueAsNumber)}
	/>
	{#if !readonly}
		<button type="button" class="needs-js quiet" aria-label="More: {label}" onclick={() => step(1)}>
			<Icon name="plus" />
		</button>
	{/if}
</div>

<style>
	div {
		display: inline-flex;
		align-items: center;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--surface);
	}
	div:has(input:read-only) {
		border-color: var(--line);
		color: var(--ink-2);
	}
	div:has(input:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
	input {
		width: 4.5rem;
		border: 0;
		background: none;
		text-align: center;
		outline: none;
	}
	button {
		min-width: 2.5rem;
		border-radius: calc(var(--radius) - 1px);
	}
</style>
