<script lang="ts">
	import { refreshAll, replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Flag from '#lib/components/Flag.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Loading from '#lib/components/Loading.svelte';
	import Pills from '#lib/components/Pills.svelte';
	import RelaySetup from '#lib/components/RelaySetup.svelte';
	import Select from '#lib/components/Select.svelte';
	import Status from '#lib/components/Status.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import Table from '#lib/components/Table.svelte';
	import { formatAgo } from '#lib/content.ts';
	import { millis, send, watch, whereabouts } from '#lib/fleet.ts';
	import { COUNTRIES } from '#lib/payouts.ts';
	import { setup } from '#lib/relay.ts';
	import { matching, ordered } from '#lib/relays.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let adding = $state(false);
	/** The relay that was just added. */
	let added = $state('');
	let fresh = $derived(data.relays.find((r) => r.id === added));
	let chosen = $state<string | null>(null);
	let online = $derived(data.relays.filter((r) => r.online));
	// Kept in the address, so that a reload or a link shows the same.
	const asked = page.url.searchParams;
	let words = $state(asked.get('q') ?? '');
	let which = $state((asked.get('state') ?? 'all') as 'all' | 'online' | 'offline');
	let sorted = $state({ by: asked.get('sort') ?? 'Name', down: asked.has('down') });
	let wanted = $state(Number(asked.get('page')) || 1);
	const sort = (by: string) => ((sorted = { by, down: sorted.by === by && !sorted.down }), (wanted = 1));
	const PER = 20;
	/** Of the list and the table; the globe keeps all. */
	let found = $derived(matching(data.relays, words, which));
	let pages = $derived(Math.max(1, Math.ceil(found.length / PER)));
	let at = $derived(Math.min(Math.max(1, wanted), pages));
	let shown = $derived(ordered(found, sorted.by, sorted.down).slice((at - 1) * PER, at * PER));
	$effect(() => {
		const kept: [string, string, boolean][] = [
			['view', 'globe', data.globe],
			['q', words, !!words],
			['state', which, which !== 'all'],
			['sort', sorted.by, sorted.by !== 'Name'],
			['down', '', sorted.down],
			['page', String(at), at > 1]
		];
		const query = new URLSearchParams(kept.filter(([, , keep]) => keep).map(([k, v]) => [k, v]));
		const search = query.size ? `?${query}` : '';
		if (search !== location.search) replaceState(`${location.pathname}${search}`, page.state);
	});
	/** One mark for each country, however many relays are there. */
	let places = $derived(
		[...new Set(data.relays.map((r) => r.country).filter(Boolean))].map((country) => {
			const here = data.relays.filter((r) => r.country === country);
			const good = here.some((r) => r.online);
			const count = here.length > 1 ? `, ${here.length} relays` : '';
			return { country, good, label: `${whereabouts(country)}${count}${good ? '' : ', offline'}` };
		})
	);
	let links = $derived.by(() => {
		const country = Object.fromEntries(data.relays.map((r) => [r.id, r.country]));
		const pairs = data.relays.flatMap((r) =>
			r.peers.map((p) => [r.country, country[p.id] ?? ''].sort().join(' '))
		);
		return [...new Set(pairs)]
			.map((pair) => pair.split(' ') as [string, string])
			.filter(([from, to]) => from && to && from !== to)
			.map(([from, to]) => ({ from, to }));
	});

	async function add(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const body = Object.fromEntries(form);
		const answer = await send<{ id: string }>(data.csrf, 'POST', '/v1/admin/fleet/relays', body);
		if (!answer.ok) return;
		await refreshAll();
		added = answer.data.id;
	}
	async function renew(id: string) {
		if (!(await send(data.csrf, 'POST', `/v1/admin/fleet/relays/${id}/token`)).ok) return;
		await refreshAll();
		toast('There is a new code');
	}
	const close = () => ((adding = false), (added = ''));
</script>

<div class="row top" {@attach watch(fresh ? 5 : 15)}>
	<p class="muted">
		A relay carries players to servers that no port was opened for. Relays stay connected to each other, so
		players go the fastest way and another one takes over when one is gone.
	</p>
	<div class="row">
		<Switch
			label="View"
			options={[
				['/admin/fleet/relays', 'List', !data.globe],
				['/admin/fleet/relays?view=globe', 'Globe', data.globe]
			]}
		/>
		<button class="primary" onclick={() => (adding = true)}><Icon name="plus" />Add a relay</button>
	</div>
</div>

{#if data.relays.length > 1}
	<div class="find needs-js">
		<input
			type="search"
			aria-label="Search relays"
			placeholder="Name, country or address"
			bind:value={words}
			oninput={() => (wanted = 1)}
		/>
		<Pills
			label="Which relays"
			bind:value={which}
			options={[
				['all', 'All', data.relays.length],
				['online', 'Online', online.length],
				['offline', 'Offline', data.relays.length - online.length]
			]}
		/>
	</div>
	<p class="visually-hidden" role="status">{found.length} of {data.relays.length} relays shown</p>
{/if}

{#if data.relays.length && data.globe}
	<div class="split">
		<section class="panel" aria-label="Globe">
			{#await import('#lib/globe/Globe.svelte')}
				<Loading />
			{:then { default: Globe }}
				<Globe {places} {links} bind:chosen />
			{:catch}
				<p>The globe could not be loaded. The list has the same relays.</p>
			{/await}
		</section>
		<section class="panel fleet" aria-labelledby="fleet">
			<div class="sum">
				<h2 id="fleet">Relays</h2>
				<span class="muted">{online.length} of {data.relays.length} online</span>
			</div>
			{#if !found.length}<p class="muted">No relay like that.</p>{/if}
			<ul>
				{#each found as r (r.id)}
					<li class={{ chosen: !!r.country && chosen === r.country }}>
						<div class="who">
							{#if r.country}<Flag code={r.country} />{:else}<Icon name="globe" />{/if}
							<div>
								<a class="title" href="/admin/fleet/relays/{r.id}">{r.name}</a>
								<span class="muted">{whereabouts(r.country)}</span>
								{#if r.version}<span class="muted">Version {r.version}</span>{/if}
							</div>
							<Status status={r.online ? 'online' : 'offline'} />
						</div>
						{#if r.online}
							<dl>
								<div>
									<dt>Players</dt>
									<dd>{r.players}</dd>
								</div>
								<div>
									<dt>Nodes</dt>
									<dd>{r.nodes}</dd>
								</div>
								<div>
									<dt>Processor</dt>
									<dd>{r.figures ? `${Math.round(r.figures.cpu_percent)}%` : '–'}</dd>
								</div>
								<div>
									<dt>Latency</dt>
									<dd>{r.figures ? millis(r.figures.latency_ms) : '–'}</dd>
								</div>
							</dl>
							{#if r.peers.length < online.length - 1}
								<p class="alone">Connected to {r.peers.length} of {online.length - 1} other relays</p>
							{/if}
						{:else if r.last_seen_at}
							<p class="muted">Last seen {formatAgo(r.last_seen_at)}</p>
						{/if}
						{#if r.country}
							<!-- It covers the whole card, below the link of the name. -->
							<button
								class="show"
								aria-pressed={chosen === r.country}
								aria-label="Show {r.name} on the globe"
								onclick={() => (chosen = chosen === r.country ? null : r.country)}
							></button>
						{/if}
					</li>
				{/each}
			</ul>
		</section>
	</div>
{:else if data.relays.length}
	<Table
		caption="Relays"
		columns={[
			'Name',
			'Status',
			'Version',
			'Processor',
			'Memory',
			'Latency',
			'Other relays',
			'Nodes',
			'Players'
		]}
		items={shown}
		{sorted}
		onsort={sort}
	>
		{#snippet row(r)}
			<td>
				<a class="title" href="/admin/fleet/relays/{r.id}">{r.name}</a>
				<span class="muted region">
					{#if r.country}<Flag code={r.country} />{/if}{whereabouts(r.country)}
				</span>
			</td>
			<td data-label="Status">
				{#if r.enrolled}<Status status={r.online ? 'online' : 'offline'} />{:else}Waiting for its first start{/if}
				{#if r.token}
					<Copy
						text={setup(data.site, r.address, r.token).compose}
						what="Command"
						of="that starts {r.name}"
					/>
				{:else if !r.enrolled}
					<button type="button" onclick={() => renew(r.id)}>
						Make a new code<span class="visually-hidden"> for {r.name}</span>
					</button>
				{/if}
				{#if r.draining}<span class="muted region">No new players</span>{/if}
			</td>
			<td data-label="Version">{r.version || '–'}</td>
			<td data-label="Processor">{r.figures ? `${Math.round(r.figures.cpu_percent)}%` : '–'}</td>
			<td data-label="Memory">
				{r.figures?.memory_total_mb
					? `${Math.round((r.figures.memory_mb / r.figures.memory_total_mb) * 100)}%`
					: '–'}
			</td>
			<td data-label="Latency">{r.figures ? millis(r.figures.latency_ms) : '–'}</td>
			<td data-label="Other relays">{r.peers.length}</td>
			<td data-label="Nodes">{r.nodes}</td>
			<td data-label="Players">{r.players}</td>
		{/snippet}
	</Table>
	{#if pages > 1}
		<nav class="paging" aria-label="Pages of relays">
			<button type="button" disabled={at === 1} onclick={() => (wanted = at - 1)}>Previous</button>
			<span class="muted">Page {at} of {pages}</span>
			<button type="button" disabled={at === pages} onclick={() => (wanted = at + 1)}>Next</button>
		</nav>
	{/if}
{:else}
	<EmptyState title="No relay yet">
		<p>Until there is one, players can only join servers with an open port.</p>
	</EmptyState>
{/if}

<div class="wide">
	<Dialog bind:open={() => adding, (v) => !v && close()} title="Add a relay">
		{#if fresh?.token}
			<div class="stack">
				<RelaySetup
					site={data.site}
					address={fresh.address}
					code={fresh.token}
					until={fresh.token_until}
					renew={() => renew(added)}
				/>
				<div class="answers"><button onclick={close}>Close</button></div>
			</div>
		{:else if fresh}
			<div class="stack">
				<p>{fresh.name} is registered and connects now.</p>
				<div class="answers"><button class="primary" onclick={close}>Done</button></div>
			</div>
		{:else if adding}
			<form class="stack" onsubmit={add}>
				<Field label="Name">
					{#snippet control(props)}<input name="name" required maxlength="60" {...props} />{/snippet}
				</Field>
				<Field label="Country" hint="Found out when the relay connects, unless you choose one.">
					{#snippet control(props)}
						<Select
							name="country"
							label="Country"
							options={[{ value: '', label: 'Automatic' }, ...COUNTRIES]}
							{...props}
						/>
					{/snippet}
				</Field>
				<Field label="Address" hint="As the internet reaches it, with the port. TCP and UDP must be open.">
					{#snippet control(props)}
						<input name="address" required placeholder="relay.example.net:25560" {...props} />
					{/snippet}
				</Field>
				<div class="answers">
					<button type="button" onclick={close}>Cancel</button>
					<button class="primary">Add the relay</button>
				</div>
			</form>
		{/if}
	</Dialog>
</div>

<style>
	.top {
		justify-content: space-between;
	}
	.find {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
	}
	.find input {
		flex: 1 1 14rem;
		max-width: 24rem;
	}
	.top p {
		max-width: 38rem;
	}
	.split > .panel {
		padding: 1rem;
	}
	.fleet,
	.fleet ul {
		display: grid;
		align-content: start;
		gap: 0.75rem;
	}
	.fleet ul {
		padding: 0;
		list-style: none;
	}
	/* Many relays scroll beside the globe, which stays in sight. */
	.fleet ul {
		max-height: min(40rem, 70svh);
		overflow-y: auto;
		padding: 0 0.25rem 0 0;
	}
	.sum {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		padding: 0.25rem 0.25rem 0;
	}
	h2 {
		font-size: 1.125rem;
	}
	li {
		position: relative;
		display: grid;
		gap: 0.75rem;
		padding: 0.9rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--ground);
	}
	li:has(.show:hover) {
		border-color: var(--ink-2);
	}
	.chosen,
	.chosen:has(.show:hover) {
		border-color: var(--accent);
		box-shadow: inset 0 0 0 1px var(--accent);
	}
	li p {
		font-size: var(--small);
	}
	.who {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.who > :global(img) {
		width: 2.1rem;
		height: 1.4rem;
	}
	.who > :global(svg) {
		width: 2.1rem;
	}
	.who > div {
		display: grid;
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.who .muted {
		font-size: var(--small);
	}
	.who .title {
		position: relative;
		z-index: 1;
		justify-self: start;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(4, auto);
		justify-content: space-between;
		gap: 0.5rem;
		margin: 0;
	}
	dt {
		color: var(--ink-2);
		font-size: 0.8125rem;
	}
	dd {
		margin: 0;
		font-weight: 500;
		font-variant-numeric: tabular-nums;
	}
	.alone {
		color: var(--bad);
	}
	.show {
		position: absolute;
		inset: 0;
		min-height: 0;
		border: 0;
		border-radius: inherit;
		background: none;
		box-shadow: none;
	}
	.region {
		display: flex;
		align-items: center;
		gap: 0.45rem;
		font-size: var(--small);
		font-weight: 400;
	}
	.paging {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 1rem;
	}
	.wide {
		--dialog: 44rem;
	}
</style>
