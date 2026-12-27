<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	/** `svg` is an icon from a managed list, `icon` one of ours; `count` is how many results it would leave. */
	export type Choice = { id: string; name: string; svg?: string; icon?: IconName; count?: number };
</script>

<script lang="ts">
	import { formatCount } from '#lib/content.ts';
	import Few from './Few.svelte';
	import Icon from './Icon.svelte';
	import Mark from './Mark.svelte';
	// One filter of the search. Any number of its choices can be on, and with `off` they can also be
	// left out of the results. `clear` leads to the results without this filter.
	type Props = {
		name: string;
		legend: string;
		options: Choice[];
		on: string[];
		off?: string[];
		keep?: number;
		/** Has a field that finds among many choices. */
		wide?: boolean;
		clear: string;
	};
	let { name, legend, options, on, off, keep = 8, wide = false, clear }: Props = $props();
	const uid = $props.id();
	let typed = $state('');
	const isChosen = (id: string) => on.includes(id) || !!off?.includes(id);
	let shown = $derived(
		options.filter(
			(o) =>
				// What is chosen stays, or sending the form would forget it.
				isChosen(o.id) || o.name.toLowerCase().includes(typed.trim().toLowerCase())
		)
	);
	/** Wanted and left out at once makes no sense. */
	function alone(e: Event & { currentTarget: HTMLInputElement }) {
		if (!e.currentTarget.checked) return;
		const pair = e.currentTarget.closest('.pair')!;
		for (const input of pair.querySelectorAll('input')) if (input !== e.currentTarget) input.checked = false;
	}
</script>

<fieldset>
	<legend>{legend}</legend>
	{#if options.some((o) => isChosen(o.id))}
		<a class="clear" href={clear} data-sveltekit-reset="false">
			Clear<span class="visually-hidden"> {legend}</span>
		</a>
	{/if}
	{#if wide}
		<!-- It narrows what is offered, not the results. -->
		<input
			class="needs-js"
			type="search"
			placeholder="Find a version"
			aria-label="Find in {legend}"
			autocomplete="off"
			bind:value={typed}
			onchange={(e) => e.stopPropagation()}
			onkeydown={(e) => e.key === 'Enter' && e.preventDefault()}
		/>
	{/if}
	<Few items={shown} keep={typed ? 40 : keep} label={legend} key={(o) => o.id}>
		{#snippet each(o)}
			<span class={['pair', { none: o.count === 0 }]}>
				<label>
					<input
						type="checkbox"
						{name}
						value={o.id}
						checked={on.includes(o.id)}
						aria-label={o.name}
						aria-describedby={o.count ? `${uid}-${o.id}` : undefined}
						onchange={alone}
					/>
					{#if o.icon}<Icon name={o.icon} />{:else}<Mark svg={o.svg ?? ''} />{/if}{o.name}
					{#if o.count}
						<small id="{uid}-{o.id}">
							{formatCount(o.count)}<span class="visually-hidden"> results</span>
						</small>
					{/if}
				</label>
				{#if off}
					<label class="not" data-tip="Leave out {o.name}">
						<input
							type="checkbox"
							name="not_{name}"
							value={o.id}
							checked={off.includes(o.id)}
							onchange={alone}
						/>
						<Icon name="ban" /><span class="visually-hidden">Leave out {o.name}</span>
					</label>
				{/if}
			</span>
		{/snippet}
	</Few>
	{#if typed && !shown.length}<p class="muted">Nothing is called that.</p>{/if}
</fieldset>

<style>
	fieldset {
		position: relative;
		display: grid;
		gap: 0.5rem;
	}
	legend {
		/* Out of the border, so that Clear can stand beside it. */
		float: left;
		font-weight: 600;
	}
	.clear {
		position: absolute;
		top: 0;
		right: 0;
		font-size: var(--small);
	}
	input[type='search'] {
		min-height: 2.5rem;
	}
	.pair {
		display: inline-flex;
		overflow: hidden;
		border: 1px solid var(--line-strong);
		border-radius: 0.6rem;
	}
	.none {
		border-color: var(--line);
		color: var(--ink-2);
	}
	label {
		position: relative;
		display: inline-flex;
		align-items: center;
		gap: 0.45rem;
		min-height: 2.1rem;
		padding: 0 0.7rem;
		font-size: var(--small);
		font-weight: 400;
		line-height: 1;
		cursor: pointer;
	}
	label input {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		opacity: 0;
		cursor: pointer;
	}
	label:hover {
		background: var(--hover);
	}
	.not {
		padding: 0 0.6rem;
		border-inline-start: 1px solid var(--line);
		color: var(--ink-2);
	}
	small {
		color: var(--ink-2);
		font-size: 0.8125rem;
		font-variant-numeric: tabular-nums;
	}
	.pair:has(:checked) {
		border-color: var(--chosen);
	}
	label:has(:checked) {
		background: var(--chosen);
		color: var(--on-chosen);
	}
	label:has(:checked) small {
		color: inherit;
	}
	.pair:has(.not :checked) {
		border-color: var(--bad);
	}
	.not:has(:checked) {
		background: var(--bad);
		color: var(--surface);
	}
	.pair:has(.not :checked) > label:first-child {
		color: var(--ink-2);
		text-decoration: line-through;
	}
	.pair:has(:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
	@media (pointer: coarse) {
		label {
			min-height: 2.6rem;
		}
	}
	@media (forced-colors: active) {
		label:has(:checked) {
			background: Highlight;
			color: HighlightText;
			forced-color-adjust: none;
		}
	}
</style>
