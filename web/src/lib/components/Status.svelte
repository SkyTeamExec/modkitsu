<script lang="ts">
	// What a server or node is doing, said in words; the dot only repeats it.
	let { status }: { status: string } = $props();
	let tone = $derived(
		['running', 'online'].includes(status)
			? 'ok'
			: ['crashed', 'failed'].includes(status)
				? 'bad'
				: ['installing', 'starting', 'stopping'].includes(status)
					? 'warn'
					: ''
	);
</script>

<span class={tone}>{status[0]!.toUpperCase() + status.slice(1)}</span>

<style>
	span {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		white-space: nowrap;
	}
	span::before {
		content: '';
		width: 0.6rem;
		height: 0.6rem;
		border-radius: 50%;
		background: var(--line-strong);
	}
	.ok::before {
		background: var(--ok);
	}
	.warn::before {
		background: var(--warn);
	}
	.bad::before {
		background: var(--bad);
	}
</style>
