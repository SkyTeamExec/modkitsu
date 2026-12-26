<script lang="ts">
	import { onMount } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import Options from './Options.svelte';
	// A field that takes any text and offers some. Without JavaScript the browser offers them.
	type Props = Omit<HTMLInputAttributes, 'list'> & { options: string[]; label: string };
	let { options, label, value = '', ...rest }: Props = $props();
	const own = $props.id();
	let input = $state<HTMLInputElement>();
	let ours = $state(false);
	let open = $state(false);
	let active = $state(-1);
	let typed = $state('');
	let fits = $derived(
		options.filter((o) => o.toLowerCase().includes(typed.toLowerCase())).map((o) => ({ value: o, label: o }))
	);
	onMount(() => void (ours = true));

	function show(filter: string) {
		typed = filter;
		active = -1;
		open = fits.length > 0;
	}
	function pick(n: number) {
		open = false;
		input!.value = fits[n]!.value;
		input!.dispatchEvent(new Event('input', { bubbles: true }));
		open = false;
		input!.dispatchEvent(new Event('change', { bubbles: true }));
	}
	function keydown(e: KeyboardEvent) {
		const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
		if (by) {
			e.preventDefault();
			if (!open) show('');
			else active = (active + by + fits.length) % fits.length;
		} else if (e.key === 'Escape' && open) {
			e.preventDefault();
			open = false;
		} else if (e.key === 'Enter' && open && active >= 0) {
			e.preventDefault();
			pick(active);
		}
	}
</script>

<input
	{...rest}
	{value}
	bind:this={input}
	autocomplete="off"
	list={ours ? undefined : `${own}-native`}
	role={ours ? 'combobox' : undefined}
	aria-autocomplete={ours ? 'list' : undefined}
	aria-expanded={ours ? open : undefined}
	aria-controls={ours ? `${own}-list` : undefined}
	aria-activedescendant={open && active >= 0 ? `${own}-list-${active}` : undefined}
	onkeydown={keydown}
	onclick={() => show('')}
	oninput={(e) => show(e.currentTarget.value)}
	onblur={() => (open = false)}
/>
{#if ours}
	<Options
		id="{own}-list"
		{label}
		options={fits}
		anchor={input}
		mode="manual"
		bind:open
		bind:active
		onpick={pick}
	/>
{:else}
	<datalist id="{own}-native">
		{#each options as option (option)}<option value={option}></option>{/each}
	</datalist>
{/if}
