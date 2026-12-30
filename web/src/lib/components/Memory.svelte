<script lang="ts">
	import Field from './Field.svelte';
	import { size } from '#lib/fleet.ts';
	// How much memory a server gets. `max` is what its node and plan leave, in MB.
	let { value = 2048, max, hint }: { value?: number; max: number; hint?: string } = $props();
	let top = $derived(Math.max(1024, Math.floor(max / 256) * 256));
	let now = $derived(Math.min(value, top));
</script>

<Field label="Memory" {hint}>
	{#snippet control(props)}
		<div class="row">
			<input name="memory" type="range" min="512" max={top} step="256" bind:value={now} {...props} />
			<output for={props.id}>{size(now * 2 ** 20)}</output>
		</div>
	{/snippet}
</Field>

<style>
	input {
		flex: 1;
	}
	output {
		min-width: 5rem;
		font-weight: 500;
		font-variant-numeric: tabular-nums;
		text-align: end;
	}
</style>
