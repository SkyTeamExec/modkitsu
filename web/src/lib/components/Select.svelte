<script lang="ts">
	import { onMount } from 'svelte';
	import Icon from './Icon.svelte';
	import Options, { type Option } from './Options.svelte';
	// The browser's own select carries the value, and is what people without JavaScript use.
	type Props = {
		name: string;
		options: Option[];
		value?: string;
		id?: string;
		label: string;
		'aria-describedby'?: string;
		'aria-invalid'?: true;
	};
	let { name, options, value = '', id, label, ...aria }: Props = $props();
	const own = $props.id();
	let native: HTMLSelectElement;
	let button = $state<HTMLButtonElement>();
	let ours = $state(false);
	let open = $state(false);
	let active = $state(0);
	let picked = $derived(value);
	let at = $derived(
		Math.max(
			0,
			options.findIndex((o) => o.value === picked)
		)
	);

	onMount(() => {
		ours = true;
		// What was chosen before this ran, or what the browser filled in again.
		picked = native.value;
		const reset = () => setTimeout(() => (picked = native.value));
		native.form?.addEventListener('reset', reset);
		return () => native.form?.removeEventListener('reset', reset);
	});

	function pick(n: number) {
		open = false;
		if (options[n]!.value === picked) return;
		picked = options[n]!.value;
		native.value = picked;
		native.dispatchEvent(new Event('change', { bubbles: true }));
	}

	let typed = '';
	let typing: ReturnType<typeof setTimeout>;
	function keydown(e: KeyboardEvent) {
		const last = options.length - 1;
		const to = { ArrowDown: active + 1, ArrowUp: active - 1, Home: 0, End: last }[e.key];
		if (to !== undefined) {
			e.preventDefault();
			if (open) active = Math.min(last, Math.max(0, to));
			else open = true;
		} else if (open && (e.key === 'Enter' || e.key === ' ' || e.key === 'Tab')) {
			if (e.key !== 'Tab') e.preventDefault();
			pick(active);
		} else if (e.key.length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey) {
			clearTimeout(typing);
			typing = setTimeout(() => (typed = ''), 700);
			typed += e.key.toLowerCase();
			const hit = options.findIndex((o) => o.label.toLowerCase().startsWith(typed));
			if (hit >= 0) {
				open = true;
				active = hit;
			}
		}
	}
</script>

<div>
	<select
		{name}
		bind:this={native}
		id={ours ? undefined : id}
		class={{ 'visually-hidden': ours }}
		tabindex={ours ? -1 : undefined}
		aria-hidden={ours || undefined}
		aria-label={ours || id ? undefined : label}
		value={picked}
		onchange={() => (picked = native.value)}
		{...ours ? {} : aria}
	>
		{#each options as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
	</select>
	{#if ours}
		<button
			type="button"
			{id}
			bind:this={button}
			role="combobox"
			aria-haspopup="listbox"
			aria-expanded={open}
			aria-controls="{own}-list"
			aria-activedescendant={open ? `${own}-list-${active}` : undefined}
			aria-label={id ? undefined : label}
			popovertarget="{own}-list"
			onkeydown={keydown}
			onclick={() => (active = at)}
			{...aria}
		>
			<span>{options[at]?.label}</span><Icon name="down" />
		</button>
		<Options
			id="{own}-list"
			{label}
			{options}
			chosen={picked}
			anchor={button}
			mode="auto"
			bind:open
			bind:active
			onpick={pick}
		/>
	{/if}
</div>

<style>
	div {
		position: relative;
		min-width: 0;
	}
	button {
		justify-content: space-between;
		width: 100%;
		padding: 0 0.85rem;
		border-radius: var(--radius);
		font-weight: 400;
	}
	span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	button > :global(svg) {
		color: var(--ink-2);
		transition: transform 0.35s var(--spring);
	}
	[aria-expanded='true'] > :global(svg) {
		transform: rotate(180deg);
	}
	[aria-invalid] {
		border-color: var(--bad);
	}
</style>
