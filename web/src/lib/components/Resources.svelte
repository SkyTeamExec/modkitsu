<script lang="ts">
	import type { components } from '#lib/api/schema.d.ts';
	import { cores, size } from '#lib/fleet.ts';
	import Field from './Field.svelte';
	// What a server gets of its node. The sliders end where the other servers of the node begin.
	type Amounts = components['schemas']['amounts'];
	type Props = {
		value?: Amounts;
		/** What can be given to it. Nothing: only its owner knows the node. */ max?: Amounts;
		hint?: string;
	};
	let { value, max, hint }: Props = $props();
	const whole = (n: number, step: number) => Math.floor(n / step) * step;
	let top = $derived({
		memory: Math.max(512, whole(max?.memory_mb ?? 16384, 256), value?.memory_mb ?? 0),
		cpu: Math.max(whole(max?.cpu_percent ?? 0, 50), value?.cpu_percent ?? 0),
		disk: Math.max(whole(max?.disk_mb ?? 0, 1024), value?.disk_mb ?? 0)
	});
	let memory = $derived(Math.min(value?.memory_mb ?? 2048, top.memory));
	let cpu = $derived(Math.min(value?.cpu_percent ?? 0, top.cpu));
	let disk = $derived(Math.min(value?.disk_mb ?? 0, top.disk));
	const mb = (n: number) => size(n * 2 ** 20);
</script>

<div class="amounts">
	<Field label="Memory" hint={max ? `The node has ${mb(max.memory_mb)} left for it.` : undefined}>
		{#snippet control(props)}
			<div class="row">
				<input
					name="memory"
					type="range"
					min="512"
					max={top.memory}
					step="256"
					bind:value={memory}
					{...props}
				/>
				<output for={props.id}>{mb(memory)}</output>
			</div>
		{/snippet}
	</Field>
	<Field
		label="Processor"
		hint={cpu ? 'It never gets more than this.' : 'It uses what the other servers leave free.'}
	>
		{#snippet control(props)}
			<div class="row">
				<input
					name="cpu"
					type="range"
					min="0"
					max={top.cpu}
					step="50"
					disabled={!top.cpu}
					aria-valuetext={cpu ? cores(cpu) : 'Shared'}
					bind:value={cpu}
					{...props}
				/>
				<output for={props.id}>{cpu ? cores(cpu) : 'Shared'}</output>
			</div>
		{/snippet}
	</Field>
	<Field
		label="Storage"
		hint={disk
			? 'It is stopped when its files grow past this.'
			: 'It uses what the other servers leave free.'}
	>
		{#snippet control(props)}
			<div class="row">
				<input
					name="disk"
					type="range"
					min="0"
					max={top.disk}
					step="1024"
					disabled={!top.disk}
					aria-valuetext={disk ? mb(disk) : 'Shared'}
					bind:value={disk}
					{...props}
				/>
				<output for={props.id}>{disk ? mb(disk) : 'Shared'}</output>
			</div>
		{/snippet}
	</Field>
</div>
{#if hint}<p class="muted">{hint}</p>{/if}

<style>
	.amounts {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr));
		gap: 1rem 1.5rem;
	}
	input {
		flex: 1;
		min-width: 0;
	}
	.row {
		flex-wrap: nowrap;
	}
	output {
		min-width: 5rem;
		font-weight: 500;
		font-variant-numeric: tabular-nums;
		text-align: end;
	}
	.muted {
		font-size: var(--small);
	}
</style>
