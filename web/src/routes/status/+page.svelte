<script lang="ts">
	import Flag from '#lib/components/Flag.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Loading from '#lib/components/Loading.svelte';
	import Uptime from '#lib/components/Uptime.svelte';
	import { millis } from '#lib/fleet.ts';
	import { poll } from '#lib/poll.ts';

	let { data } = $props();
	const regions = new Intl.DisplayNames('en', { type: 'region' });
	const place = (country: string) => (country ? regions.of(country)! : 'Place unknown');

	let partsDown = $derived(data.parts.filter((p) => !p.up).length);
	let relaysDown = $derived(data.relays.filter((r) => !r.online).length);
	let working = $derived(data.relays.length - relaysDown);

	/** One mark for each country; it is good when every relay there is. */
	let places = $derived(
		[...Map.groupBy(data.relays, (r) => r.country)]
			.filter(([country]) => country)
			.map(([country, there]) => {
				const good = there.every((r) => r.online);
				const many = there.length > 1 ? `, ${there.length} relays` : '';
				return { country, good, label: `${place(country)}${many}, ${good ? 'working' : 'not working'}` };
			})
	);
	let chosen = $state<string | null>(null);
	/** One line for each two countries whose relays reach each other. */
	let links = $derived.by(() => {
		const pairs = data.relays.flatMap((r) =>
			r.peers.map((p) => [r.country, data.relays[p.relay - 1]?.country ?? ''].sort().join(' '))
		);
		return [...new Set(pairs)]
			.map((pair) => pair.split(' ') as [string, string])
			.filter(([from, to]) => from && to && from !== to)
			.map(([from, to]) => ({ from, to }));
	});
	$effect(() => poll(15_000));
</script>

<Head title="Status" />

<div class="stack page">
	<h1>Status</h1>
	<div class={['panel', 'summary', partsDown || relaysDown ? 'down' : 'up']}>
		<Icon name={partsDown || relaysDown ? 'warning' : 'check'} />
		<div>
			<p>
				<strong>{partsDown || relaysDown ? 'Something is not working.' : 'Everything is working.'}</strong>
			</p>
			<p class="muted">
				{data.parts.length - partsDown} of {data.parts.length} parts of the site
				{#if data.relays.length}and {working} of {data.relays.length} relays{/if} work. Checked at
				{new Date(data.checked).toISOString().slice(11, 19)} UTC; this page updates by itself.
			</p>
		</div>
	</div>

	{#if data.relays.length}
		<section class="stack" aria-labelledby="relays">
			<h2 id="relays">Relays</h2>
			<p class="muted">A relay carries players to servers that no port was opened for.</p>
			<div class="panel relays">
				<div>
					{#await import('#lib/globe/Globe.svelte')}
						<Loading />
					{:then { default: Globe }}
						<Globe {places} {links} bind:chosen />
					{:catch}
						<p>The globe could not be loaded. The list has the same relays.</p>
					{/await}
				</div>
				<ul>
					{#each data.relays as relay, i (i)}
						<li class={{ chosen: !!relay.country && chosen === relay.country }}>
							{#if relay.country}<Flag code={relay.country} />{:else}<Icon name="globe" />{/if}
							<span class="name">
								Relay {i + 1}
								<span class="muted">{place(relay.country)}</span>
							</span>
							<span class={relay.online ? 'up' : 'down'}>{relay.online ? 'Working' : 'Not working'}</span>
							<span class="reaches muted">
								{#each relay.peers as peer (peer.relay)}
									<span>
										<Icon name="link" />Relay {peer.relay}{peer.latency_ms
											? `, ${millis(peer.latency_ms)}`
											: ''}
									</span>
								{:else}
									{#if data.relays.length > 1}<span>Not connected to another relay</span>{/if}
								{/each}
							</span>
							<Uptime days={relay.days} now={data.checked} />
							{#if relay.country}
								<button
									type="button"
									aria-pressed={chosen === relay.country}
									aria-label="Show relay {i + 1} on the globe"
									onclick={() => (chosen = chosen === relay.country ? null : relay.country)}
								></button>
							{/if}
						</li>
					{/each}
				</ul>
			</div>
		</section>
	{/if}

	<section class="stack" aria-labelledby="parts">
		<h2 id="parts">Site</h2>
		<ul class="parts">
			{#each data.parts as part (part.name)}
				<li class="panel">
					<span>{part.name}</span>
					<span class={['state', part.up ? 'up' : 'down']}>
						<Icon name={part.up ? 'check' : 'warning'} />{part.up ? 'Working' : 'Not working'}
					</span>
					<Uptime days={part.days} now={data.checked} />
				</li>
			{/each}
		</ul>
	</section>
</div>

<style>
	.page {
		gap: 2.5rem;
	}
	h1 {
		margin-bottom: -1rem;
	}
	h2 {
		font-size: 1.25rem;
	}
	ul {
		margin: 0;
		list-style: none;
	}
	.up {
		color: var(--ok);
	}
	.down {
		color: var(--bad);
	}
	.summary {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1rem 1.25rem;
		padding: 1.5rem;
		border-color: currentColor;
	}
	.summary > :global(svg) {
		flex: none;
		width: 2.5rem;
		height: 2.5rem;
	}
	.summary > div {
		flex: 1 1 16rem;
		color: var(--ink);
	}
	.summary p {
		margin: 0;
	}
	.summary strong {
		font-size: 1.375rem;
	}
	/* The list stands under the globe, as wide as the panel: few relays leave no hole beside it. */
	.relays {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 1rem;
		padding: 1rem;
	}
	/* The whole planet and what stands under it fit a window together. */
	.relays :global(.ball) {
		max-width: min(30rem, 60svh);
	}
	.relays > ul {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr));
		gap: 0.5rem;
		padding: 0;
	}
	.relays li {
		position: relative;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		padding: 0.75rem 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
	}
	.relays li.chosen,
	.relays li:has(button:hover) {
		background: var(--hover);
	}
	.reaches {
		display: flex;
		flex-basis: 100%;
		flex-wrap: wrap;
		gap: 0.25rem 1rem;
		font-size: var(--small);
	}
	.reaches span {
		display: inline-flex;
		align-items: center;
		gap: 0.35rem;
	}
	.reaches :global(svg) {
		width: 0.9rem;
		height: 0.9rem;
	}
	.name {
		display: grid;
		flex: 1;
	}
	/* Covers the row, so that all of it can be pressed. */
	.relays button {
		position: absolute;
		inset: 0;
		border: 0;
		background: none;
		box-shadow: none;
	}
	.parts {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 15rem), 1fr));
		gap: 0.75rem;
		padding: 0;
	}
	.parts li {
		display: grid;
		gap: 0.35rem;
		padding: 1rem 1.25rem;
	}
	.state {
		display: flex;
		align-items: center;
		gap: 0.4rem;
		font-size: var(--small);
	}
	.state :global(svg) {
		width: 1rem;
		height: 1rem;
	}
	/* On a phone the buttons would lie on the planet and hide a place: they stand under it. */
	@media (max-width: 40rem) {
		.relays :global(.tools) {
			position: static;
			display: flex;
			justify-content: center;
		}
	}
</style>
