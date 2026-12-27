<script lang="ts" module>
	export type Option = { value: string; label: string };
</script>

<script lang="ts">
	import { place } from '#lib/popup.ts';
	import Icon from './Icon.svelte';
	// The list that Select and Suggest open. They keep the focus and drive it with the keyboard.
	type Props = {
		id: string;
		label: string;
		options: Option[];
		active: number;
		chosen?: string;
		anchor?: HTMLElement;
		mode: 'auto' | 'manual';
		open: boolean;
		onpick: (n: number) => void;
	};
	let {
		id,
		label,
		options,
		active = $bindable(),
		chosen,
		anchor,
		mode,
		open = $bindable(),
		onpick
	}: Props = $props();
	let list: HTMLElement;

	$effect(() => {
		if (open === list.matches(':popover-open')) return;
		if (open) list.showPopover();
		else list.hidePopover();
	});
	$effect(() => {
		if (open) list.children[active]?.scrollIntoView({ block: 'nearest' });
	});
</script>

<svelte:window onresize={() => (open = false)} />
<!-- The browser closes the other mode itself. A tap beside a field need not take its focus. -->
<svelte:document
	onpointerdown={(e) => {
		if (open && mode === 'manual' && !(e.target as Element).closest(`#${id}`) && e.target !== anchor)
			open = false;
	}}
/>
<ul
	{id}
	class="pop"
	popover={mode}
	role="listbox"
	aria-label={label}
	bind:this={list}
	ontoggle={(e) => {
		open = e.newState === 'open';
		if (open && anchor) place(list, anchor, { stretch: true });
	}}
>
	{#each options as option, n (option.value)}
		<!-- The field that owns the list handles the keys. -->
		<!-- svelte-ignore a11y_click_events_have_key_events -->
		<li
			id="{id}-{n}"
			role="option"
			aria-selected={chosen === option.value}
			class={{ active: n === active }}
			onpointermove={() => (active = n)}
			onpointerdown={(e) => e.preventDefault()}
			onclick={() => onpick(n)}
		>
			{option.label}{#if chosen === option.value}<Icon name="check" />{/if}
		</li>
	{/each}
</ul>

<style>
	ul {
		overflow-y: auto;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		min-height: 2.5rem;
		padding: 0.35rem 0.75rem;
		border-radius: 0.55rem;
		cursor: pointer;
	}
	.active {
		background: var(--hover);
	}
	[aria-selected='true'] {
		font-weight: 500;
	}
	li > :global(svg) {
		color: var(--link);
	}
	@media (forced-colors: active) {
		.active {
			outline: 2px solid;
			outline-offset: -2px;
		}
	}
</style>
