<script lang="ts">
	import Icon from '#web/lib/components/Icon.svelte';
	import { formatBytes } from '#web/lib/content.ts';
	import { api } from './api.ts';
	import { app, wake } from './state.svelte.ts';
	import { left, speed } from './words.ts';

	let job = $derived(app.job);
	let fast = $derived(speed(app.samples));
	let rest = $derived(job ? left(job.total - job.done, fast) : '');
	let stopping = $state(false);
	$effect(() => {
		if (!job) stopping = false;
	});
</script>

<!-- Always there, below every page: what goes on, and what went wrong. -->
<div class="bar">
	{#if app.problem}
		<div class="panel line" role="alert">
			<Icon name="warning" />
			<p>{app.problem}</p>
			<button type="button" class="quiet" aria-label="Close" onclick={() => (app.problem = '')}>
				<Icon name="close" />
			</button>
		</div>
	{/if}
	{#if job}
		<section class="panel" aria-label="What the launcher does">
			<div class="line">
				<p role="status"><strong>{job.title}</strong> <span class="muted">{job.stage}</span></p>
				<button
					type="button"
					disabled={stopping}
					onclick={() => {
						stopping = true;
						api.stopJob();
						wake();
					}}
				>
					{stopping ? 'Stopping' : 'Stop'}
				</button>
			</div>
			<progress
				value={job.total ? Math.min(job.done, job.total) : undefined}
				max={job.total || 1}
				aria-label={job.stage}
			></progress>
			{#if job.total}
				<p class="muted numbers">
					<span>{formatBytes(Math.min(job.done, job.total))} of {formatBytes(job.total)}</span>
					<span>{[fast && `${formatBytes(fast)}/s`, rest].filter(Boolean).join(', ')}</span>
				</p>
			{/if}
		</section>
	{/if}
</div>

<style>
	.bar {
		display: grid;
		gap: 0.5rem;
		padding: 0 0.75rem;
	}
	.bar > :last-child {
		margin-bottom: 0.75rem;
	}
	.panel {
		display: grid;
		gap: 0.6rem;
		padding: 0.75rem 1rem;
	}
	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
	}
	[role='alert'] {
		border-color: var(--bad);
	}
	[role='alert'] > :global(svg) {
		flex: none;
		color: var(--bad);
		font-size: 1.25rem;
	}
	[role='alert'] p {
		flex: 1;
		min-width: 0;
		max-height: 8rem;
		overflow-y: auto;
	}
	strong {
		font-weight: 500;
	}
	.numbers {
		display: flex;
		justify-content: space-between;
		font-size: var(--small);
		font-variant-numeric: tabular-nums;
	}
	section button {
		min-height: 2.25rem;
	}
</style>
