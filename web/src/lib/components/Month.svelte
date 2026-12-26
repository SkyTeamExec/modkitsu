<script lang="ts">
	import { onMount } from 'svelte';
	import { unfold } from '#lib/popup.ts';
	import Icon from './Icon.svelte';
	// A month of a year, as "2026-12". The browser's own field carries the value.
	type Props = {
		name: string;
		label: string;
		value?: string;
		min?: string;
		max?: string;
		id?: string;
		'aria-describedby'?: string;
		'aria-invalid'?: true;
	};
	let { name, label, value = '', min = '', max = '', id, ...aria }: Props = $props();
	const own = $props.id();
	let button = $state<HTMLButtonElement>();
	let panel = $state<HTMLElement>();
	let ours = $state(false);
	let picked = $derived(value);
	let year = $state(0);
	const names = Array.from({ length: 12 }, (_, n) =>
		new Date(Date.UTC(2000, n)).toLocaleString('en', { month: 'short', timeZone: 'UTC' })
	);
	const key = (n: number) => `${year}-${String(n + 1).padStart(2, '0')}`;
	const outside = (month: string) => (!!min && month < min) || (!!max && month > max);
	let said = $derived(
		picked ? `${names[Number(picked.slice(5)) - 1]} ${picked.slice(0, 4)}` : 'Choose a month'
	);
	onMount(() => void (ours = true));
</script>

<input
	type="month"
	{name}
	{min}
	{max}
	required
	id={ours ? `${id}-value` : id}
	class={{ 'visually-hidden': ours }}
	tabindex={ours ? -1 : undefined}
	aria-hidden={ours || undefined}
	pattern="\d{4}-\d\d"
	title="2026-12"
	bind:value={picked}
	{...ours ? {} : aria}
/>
{#if ours}
	<button
		type="button"
		{id}
		data-for="{id}-value"
		bind:this={button}
		popovertarget="{own}-panel"
		aria-haspopup="dialog"
		onclick={() => (year = Number((picked || min || max || new Date().toISOString()).slice(0, 4)))}
		{...aria}
	>
		{said}<Icon name="calendar" />
	</button>
	<div
		id="{own}-panel"
		class="pop"
		popover="auto"
		role="dialog"
		aria-label={label}
		bind:this={panel}
		ontoggle={(e) => {
			if (e.newState !== 'open') return;
			unfold(panel!, button!);
			(
				panel!.querySelector<HTMLElement>('[aria-pressed="true"]') ??
				panel!.querySelector<HTMLElement>('.months button:enabled')
			)?.focus();
		}}
	>
		<div class="year">
			<button type="button" class="quiet" aria-label="Year before" onclick={() => year--}>
				<Icon name="left" />
			</button>
			<strong aria-live="polite">{year}</strong>
			<button type="button" class="quiet" aria-label="Year after" onclick={() => year++}>
				<Icon name="right" />
			</button>
		</div>
		<div class="months">
			{#each names as month, n (month)}
				<button
					type="button"
					class="quiet"
					aria-pressed={picked === key(n)}
					disabled={outside(key(n))}
					onclick={() => {
						picked = key(n);
						panel!.hidePopover();
						button!.focus();
					}}
				>
					{month}
				</button>
			{/each}
		</div>
	</div>
{/if}

<style>
	button[popovertarget] {
		justify-content: space-between;
		padding: 0 0.85rem;
		border-radius: var(--radius);
		font-weight: 400;
	}
	.pop {
		padding: 0.75rem;
	}
	.year {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}
	.months {
		display: grid;
		grid-template-columns: repeat(3, 4.5rem);
		gap: 0.25rem;
	}
	.months button {
		border-radius: 0.55rem;
	}
	.months button:disabled {
		background: none;
		opacity: 0.5;
	}
	[aria-pressed='true'] {
		background: var(--accent);
		color: var(--on-accent);
	}
</style>
