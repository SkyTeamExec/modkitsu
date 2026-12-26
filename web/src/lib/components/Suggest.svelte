<script lang="ts">
	import { onMount } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import Options, { type Option } from './Options.svelte';
	// A field that takes any text and offers some: those of `options` that fit, or what `find` finds.
	// Without JavaScript the browser offers the options.
	type Props = Omit<HTMLInputAttributes, 'list'> & {
		options?: string[];
		find?: (text: string, signal: AbortSignal) => Promise<Option[]>;
		label: string;
	};
	let { options = [], find, label, value = '', ...rest }: Props = $props();
	const own = $props.id();
	let input = $state<HTMLInputElement>();
	let ours = $state(false);
	let open = $state(false);
	let active = $state(-1);
	let typed = $state('');
	let found = $state.raw<Option[]>([]);
	let fits = $derived(
		find
			? found
			: options
					.filter((o) => o.toLowerCase().includes(typed.toLowerCase()))
					.map((o) => ({ value: o, label: o }))
	);
	onMount(() => void (ours = true));
	$effect(() => {
		const text = typed.trim();
		if (!find || !text) return void (found = []);
		const stop = new AbortController();
		const timer = setTimeout(async () => {
			const answer = await find(text, stop.signal);
			if (stop.signal.aborted) return;
			found = answer;
			active = -1;
			open = answer.length > 0 && document.activeElement === input;
		}, 200);
		return () => {
			clearTimeout(timer);
			stop.abort();
		};
	});

	function show(filter: string) {
		typed = filter;
		active = -1;
		open = fits.length > 0;
	}
	const offer = () => show(find ? input!.value : '');
	function pick(n: number) {
		open = false;
		input!.value = fits[n]!.value;
		input!.dispatchEvent(new Event('input', { bubbles: true }));
		open = false;
		// What was just picked needs no further search.
		if (find) typed = '';
		input!.dispatchEvent(new Event('change', { bubbles: true }));
	}
	function keydown(e: KeyboardEvent) {
		const by = { ArrowDown: 1, ArrowUp: -1 }[e.key];
		if (by) {
			e.preventDefault();
			if (!open) offer();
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
	list={ours || find ? undefined : `${own}-native`}
	role={ours ? 'combobox' : undefined}
	aria-autocomplete={ours ? 'list' : undefined}
	aria-expanded={ours ? open : undefined}
	aria-controls={ours ? `${own}-list` : undefined}
	aria-activedescendant={open && active >= 0 ? `${own}-list-${active}` : undefined}
	onkeydown={keydown}
	onclick={offer}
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
{:else if !find}
	<datalist id="{own}-native">
		{#each options as option (option)}<option value={option}></option>{/each}
	</datalist>
{/if}
