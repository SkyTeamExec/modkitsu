<script lang="ts" module>
	import type { IconName } from './Icon.svelte';
	/** `svg` is an icon from a managed list, `icon` one of ours. */
	export type Pick = { id: string; name: string; svg?: string; icon?: IconName };
</script>

<script lang="ts">
	import Few from './Few.svelte';
	import Icon from './Icon.svelte';
	import Mark from './Mark.svelte';
	// Choices of which any number can be on.
	type Props = {
		name: string;
		legend: string;
		options: Pick[];
		on?: string[];
		keep?: number;
		error?: string;
	};
	let { name, legend, options, on = [], keep = 6, error }: Props = $props();
	const id = $props.id();
	// One that is no longer on the list can still be chosen, by a link for example.
	let all = $derived([
		...options,
		...on.filter((v) => !options.some((o) => o.id === v)).map((v): Pick => ({ id: v, name: v }))
	]);
</script>

<fieldset aria-describedby={error && id}>
	<legend>{legend}</legend>
	<div class="picks">
		<Few items={all} {keep} label={legend} key={(o) => o.id}>
			{#snippet each(o)}
				<label>
					<input
						type="checkbox"
						{name}
						value={o.id}
						checked={on.includes(o.id)}
						aria-invalid={error ? true : undefined}
					/>
					{#if o.icon}<Icon name={o.icon} />{:else}<Mark svg={o.svg ?? ''} />{/if}{o.name}
				</label>
			{/snippet}
		</Few>
	</div>
	{#if error}<p class="error" {id}>{error}</p>{/if}
</fieldset>

<style>
	.picks {
		display: grid;
	}
	label {
		gap: 0.45rem;
	}
	legend {
		margin-bottom: 0.5rem;
	}
	.error {
		margin-top: 0.5rem;
	}
</style>
