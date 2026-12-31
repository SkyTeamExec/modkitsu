<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Loading from '#lib/components/Loading.svelte';
	import Select from '#lib/components/Select.svelte';
	import Status from '#lib/components/Status.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import Table from '#lib/components/Table.svelte';
	import { millis, send, size, watch, whereabouts } from '#lib/fleet.ts';
	import { COUNTRIES } from '#lib/payouts.ts';

	let { data } = $props();
	let adding = $state(false);
	let command = $state('');
	let run = $state('');
	let chosen = $state<string | null>(null);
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
		const answer = await send<{ token: string }>(data.csrf, 'POST', '/v1/admin/fleet/relays', body);
		if (!answer.ok) return;
		const port = String(form.get('address')).split(':').at(-1);
		command = `mkdir -p modkitsu-relay && cd modkitsu-relay
cat > compose.yaml <<'EOF'
services:
  relay:
    image: ghcr.io/skyteamexec/modkitsu/relay:latest
    container_name: modkitsu-relay
    restart: unless-stopped
    command: --url ${data.site} --state /data/state.json
    environment:
      RELAY_TOKEN: \${RELAY_TOKEN:-}
    ports:
      - "${port}:25560/tcp"
      - "${port}:25560/udp"
    volumes:
      - relay:/data
volumes:
  relay:
    name: modkitsu-relay
EOF
RELAY_TOKEN=${answer.data.token} docker compose up -d`;
		run = [
			`docker run -d --name modkitsu-relay --restart unless-stopped -p ${port}:25560/tcp -p ${port}:25560/udp`,
			`-v modkitsu-relay:/data -e RELAY_TOKEN=${answer.data.token}`,
			`ghcr.io/skyteamexec/modkitsu/relay:latest --url ${data.site} --state /data/state.json`
		].join(' ');
		await refreshAll();
	}
	const close = () => ((adding = false), (command = ''));
</script>

<div class="row top" {@attach watch(command ? 5 : 15)}>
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
		<ul class="panel">
			{#each data.relays as r (r.id)}
				<li class={{ chosen: !!r.country && chosen === r.country }}>
					<div class="row">
						<a class="title" href="/admin/fleet/relays/{r.id}">{r.name}</a>
						<Status status={r.online ? 'online' : 'offline'} />
					</div>
					{#if r.country}
						<button
							class="quiet place"
							aria-pressed={chosen === r.country}
							onclick={() => (chosen = chosen === r.country ? null : r.country)}
						>
							<Icon name="globe" />{whereabouts(r.country)}<span class="visually-hidden">
								, show on the globe
							</span>
						</button>
					{:else}
						<span class="muted">{whereabouts(r.country)}</span>
					{/if}
					{#if r.online}
						<p class="muted">
							{r.players}
							{r.players === 1 ? 'player' : 'players'}, {r.nodes}
							{r.nodes === 1 ? 'node' : 'nodes'}, connected to {r.peers.length} of
							{data.relays.filter((x) => x.online).length - 1} other relays
						</p>
					{/if}
				</li>
			{/each}
		</ul>
	</div>
{:else if data.relays.length}
	<Table
		caption="Relays"
		columns={['Name', 'Status', 'Processor', 'Memory', 'Latency', 'Other relays', 'Nodes', 'Players']}
		items={data.relays}
	>
		{#snippet row(r)}
			<td>
				<a class="title" href="/admin/fleet/relays/{r.id}">{r.name}</a>
				<span class="muted region">{whereabouts(r.country)}</span>
			</td>
			<td data-label="Status">
				{#if r.enrolled}<Status status={r.online ? 'online' : 'offline'} />{:else}Waiting for its first start{/if}
				{#if r.draining}<span class="muted region">No new players</span>{/if}
			</td>
			<td data-label="Processor">{r.figures ? `${Math.round(r.figures.cpu_percent)}%` : '–'}</td>
			<td data-label="Memory">
				{r.figures
					? `${size(r.figures.memory_mb * 2 ** 20)} of ${size(r.figures.memory_total_mb * 2 ** 20)}`
					: '–'}
			</td>
			<td data-label="Latency">{r.figures ? millis(r.figures.latency_ms) : '–'}</td>
			<td data-label="Other relays">{r.peers.length}</td>
			<td data-label="Nodes">{r.nodes}</td>
			<td data-label="Players">{r.players}</td>
		{/snippet}
	</Table>
{:else}
	<EmptyState title="No relay yet">
		<p>Until there is one, players can only join servers with an open port.</p>
	</EmptyState>
{/if}

<div class="wide">
	<Dialog bind:open={() => adding, (v) => !v && close()} title="Add a relay">
		{#if command}
			<div class="stack">
				<p>
					Paste this into the terminal of the relay’s machine within an hour. It needs Docker, and the token
					works once.
				</p>
				<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
				<pre tabindex="0">{command}</pre>
				<details>
					<summary>Update it later<Icon name="down" /></summary>
					<p>In the same folder. Players go on over another relay meanwhile, if there is one.</p>
					<pre>docker compose pull && docker compose up -d</pre>
				</details>
				<details>
					<summary>Without Docker Compose<Icon name="down" /></summary>
					<pre>{run}</pre>
				</details>
				<div class="answers">
					<button onclick={close}>Close</button>
					<Copy text={command} what="Command" label="Copy the command" />
				</div>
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
	.top p {
		max-width: 38rem;
	}
	.split > .panel {
		padding: 1rem;
	}
	ul {
		display: grid;
		align-content: start;
		list-style: none;
	}
	li {
		display: grid;
		gap: 0.25rem;
		padding: 0.75rem 0.6rem;
		border-radius: var(--radius);
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li > .row {
		justify-content: space-between;
	}
	li p {
		font-size: var(--small);
	}
	.chosen {
		background: var(--hover);
	}
	.place {
		justify-self: start;
		min-height: 2rem;
		margin-inline-start: -0.5rem;
		padding: 0 0.5rem;
		font-weight: 400;
	}
	summary {
		display: flex;
		align-items: center;
		gap: 0.4rem;
	}
	[open] > summary > :global(svg) {
		transform: rotate(180deg);
	}
	details > :global(* + *) {
		margin-top: 0.5rem;
	}
	.region {
		display: block;
		font-size: var(--small);
		font-weight: 400;
	}
	pre {
		padding: 1rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		background: var(--ground);
		white-space: pre-wrap;
		word-break: break-word;
		max-height: 24rem;
		overflow-y: auto;
	}
	.wide {
		--dialog: 44rem;
	}
</style>
