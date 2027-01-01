<script lang="ts">
	import { uptime, type Day } from '#lib/uptime.ts';

	/** A bar for each of the last 30 days. */
	let { days, now }: { days: Day[]; now: number } = $props();
	let u = $derived(uptime(days, now));
	let bad = $derived(u.days.filter((d) => d.state === 'shaky' || d.state === 'bad').length);
</script>

<span class="uptime">
	<span
		class="bars"
		role="img"
		aria-label={u.share ? `${u.share} up in the last 30 days, ${bad} days with problems` : 'Not measured yet'}
	>
		{#each u.days as d (d.day)}
			<i
				class={d.state}
				title="{d.day}: {d.share === null ? 'not measured' : `${Math.floor(d.share * 1000) / 10}% up`}"
			></i>
		{/each}
	</span>
	<span class="share">{u.share ? `${u.share} in 30 days` : 'Not measured yet'}</span>
</span>

<style>
	.uptime {
		display: grid;
		gap: 0.35rem;
		width: 100%;
	}
	.bars {
		display: flex;
		gap: 2px;
		height: 1.25rem;
	}
	i {
		flex: 1;
		border-radius: 1px;
		background: var(--line);
	}
	.good {
		background: var(--ok);
	}
	/* Shorter as well, so that the colour is not the only sign. */
	.shaky {
		margin-top: 0.35rem;
		background: var(--warn);
	}
	.bad {
		margin-top: 0.7rem;
		background: var(--bad);
	}
	.share {
		color: var(--ink-2);
		font-size: var(--small);
	}
</style>
