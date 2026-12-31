<script lang="ts">
	import PlayerFace from './PlayerFace.svelte';
	import Roll from './Roll.svelte';
	// Who is on a server, for whoever wants to play there and for its owner.
	type Props = {
		players: number;
		most: number;
		names: string[];
		/** Whose accounts they are: of Microsoft only, or of ModKitsu too. */
		microsoft: boolean;
		running: boolean;
	};
	let { players, most, names, microsoft, running }: Props = $props();
	const id = $props.id();
	let hidden = $derived(players - names.length);
</script>

<section class="panel" aria-labelledby={id}>
	<div class="top">
		<h2 {id}>Players</h2>
		<p>
			<strong>{players}</strong>{most ? ` of ${most}` : ''}<span class="visually-hidden"> are playing</span>
		</p>
		{#if most}
			<div class="bar" aria-hidden="true"><i style:width="{Math.min(100, (players / most) * 100)}%"></i></div>
		{/if}
	</div>
	{#if names.length}
		<Roll title="Players" what="players" items={names} name={(n) => n} few={12} wide="7.5rem">
			{#snippet row(name)}
				<span class="who" title={name}><PlayerFace {name} {microsoft} /><b>{name}</b></span>
			{/snippet}
		</Roll>
		{#if hidden > 0}
			<p class="muted">
				{hidden === 1 ? 'One more plays' : `${hidden} more play`}, but the server has not said who.
			</p>
		{/if}
	{:else}
		<p class="muted">
			{players
				? 'This server does not say who they are.'
				: running
					? 'Nobody is playing right now.'
					: 'The server is not running.'}
		</p>
	{/if}
</section>

<style>
	section {
		display: grid;
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.top {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		justify-content: space-between;
		gap: 0.5rem 1rem;
	}
	.top p {
		color: var(--ink-2);
		font-variant-numeric: tabular-nums;
	}
	.top strong {
		color: var(--ink);
		font-size: 1.125rem;
	}
	.bar {
		flex-basis: 100%;
		height: 0.4rem;
		overflow: hidden;
		border-radius: 99rem;
		background: var(--line);
	}
	.bar i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: var(--accent);
	}
	.who {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		min-width: 0;
	}
	b {
		overflow: hidden;
		font-weight: 400;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
</style>
