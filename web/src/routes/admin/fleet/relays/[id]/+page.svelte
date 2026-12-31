<script lang="ts">
	import { goto, refreshAll } from '$app/navigation';
	import Dialog from '#lib/components/Dialog.svelte';
	import Facts from '#lib/components/Facts.svelte';
	import Field from '#lib/components/Field.svelte';
	import Graph from '#lib/components/Graph.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import RelaySetup from '#lib/components/RelaySetup.svelte';
	import Select from '#lib/components/Select.svelte';
	import Status from '#lib/components/Status.svelte';
	import Switch from '#lib/components/Switch.svelte';
	import { formatAgo, formatDate } from '#lib/content.ts';
	import { change, millis, send, size, watch, whereabouts } from '#lib/fleet.ts';
	import { COUNTRIES } from '#lib/payouts.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let r = $derived(data.relay);
	let m = $derived(data.metrics);
	let path = $derived(`/v1/admin/fleet/relays/${r.id}`);
	let leaving = $state(false);
	let moving = $state(false);

	type Sample = (typeof m.items)[number];
	const of = (key: Exclude<keyof Sample, 'at'>) =>
		m.items.flatMap((s) => (s[key] === null ? [] : [{ at: s.at, value: s[key] }]));
	const mb = (value: number | undefined) => size((value ?? 0) * 2 ** 20);
	const RANGES = { '1h': '1 hour', '24h': '24 hours', '7d': '7 days', '30d': '30 days' };
	let span = $derived(`in ${RANGES[data.range]}`);
	const players = (n: number) => `${n} ${n === 1 ? 'player' : 'players'}`;

	async function renew() {
		if (!(await send(data.csrf, 'POST', `${path}/token`)).ok) return;
		moving = false;
		await refreshAll();
		toast('There is a new code');
	}
	async function remove() {
		if ((await send(data.csrf, 'DELETE', path)).ok) await goto('/admin/fleet/relays');
	}
</script>

<Head title={r.name} />

<div class="row top" {@attach watch(data.range === '1h' ? 15 : 60)}>
	<div class="row">
		<a class="button" href="/admin/fleet/relays"><Icon name="left" />Relays</a>
		<h2>{r.name}</h2>
		{#if r.enrolled}<Status status={r.online ? 'online' : 'offline'} />{:else}Waiting for its first start{/if}
	</div>
	<Switch
		label="Period"
		options={Object.entries(RANGES).map(([range, text]) => [`?range=${range}`, text, data.range === range])}
	/>
</div>

{#if r.token}
	<section class="panel" aria-labelledby="connect">
		<h2 id="connect">{r.enrolled ? 'Move it to another machine' : 'Connect it'}</h2>
		<RelaySetup site={data.site} address={r.address} code={r.token} until={r.token_until} {renew} />
	</section>
{:else if !r.enrolled}
	<section class="panel" aria-labelledby="connect">
		<h2 id="connect">Connect it</h2>
		<p>The code of this relay is too old. Make a new one to connect it.</p>
		<div><button class="primary" onclick={renew}>Make a new code</button></div>
	</section>
{/if}

<div class="split">
	<section class="graphs" aria-label="What it used and carried">
		<Graph
			title="Processor"
			step={m.step_seconds}
			points={of('cpu_percent')}
			limit={100}
			say={(v) => `${Math.round(v)}%`}
		/>
		<Graph
			title={r.figures ? `Memory, of ${mb(r.figures.memory_total_mb)}` : 'Memory'}
			step={m.step_seconds}
			points={of('memory_mb')}
			limit={r.figures?.memory_total_mb}
			say={mb}
		/>
		<Graph
			title="Received from the network"
			step={m.step_seconds}
			points={of('received_bytes')}
			say={(v) => `${size(v)}/s`}
			note="{size(m.received_total)} {span}"
		/>
		<Graph
			title="Sent to the network"
			step={m.step_seconds}
			points={of('sent_bytes')}
			say={(v) => `${size(v)}/s`}
			note="{size(m.sent_total)} {span}"
		/>
		<Graph title="Latency to ModKitsu" step={m.step_seconds} points={of('latency_ms')} say={millis} />
		<Graph title="Players at once" step={m.step_seconds} points={of('players')} say={players} />
	</section>
	<div class="stack">
		<Facts
			title="About this relay"
			facts={[
				['Country', whereabouts(r.country)],
				['Address', r.address],
				['Carried', `${size(m.received_total + m.sent_total)} ${span}`],
				['Version', r.version || 'Not known'],
				...(!r.online && r.last_seen_at
					? ([['Last seen', formatAgo(r.last_seen_at)]] as [string, string][])
					: []),
				['Added on', formatDate(r.created_at)]
			]}
		/>
		{#if r.peers.length}
			<Facts
				title="Latency to other relays"
				facts={r.peers.map((p) => [data.names[p.id] ?? 'Another relay', millis(p.latency_ms)])}
			/>
		{/if}
		{#if r.node_list.length}
			<section class="panel" aria-labelledby="nodes">
				<h2 id="nodes">Latency to nodes</h2>
				<ul>
					{#each r.node_list as n (n.id)}<li>
							<span>{n.name}</span><span>{millis(n.latency_ms)}</span>
						</li>{/each}
				</ul>
			</section>
		{/if}
		<section class="panel" aria-labelledby="settings">
			<h2 id="settings">Settings</h2>
			<label class="choice">
				<input
					type="checkbox"
					role="switch"
					checked={!r.draining}
					onchange={async (e) => {
						const draining = !e.currentTarget.checked;
						if (await change(data.csrf, 'PATCH', path, { draining }))
							toast(draining ? `${r.name} takes no new players` : `${r.name} takes new players`);
						else e.currentTarget.checked = draining;
					}}
				/>
				Takes new players
			</label>
			<form
				onchange={async (e) => {
					const chosen = String(new FormData(e.currentTarget).get('country'));
					if (await change(data.csrf, 'PATCH', path, { country: chosen })) toast('The country is saved');
				}}
			>
				<Field label="Country" hint="Automatic is where the relay connects from.">
					{#snippet control(props)}
						<Select
							name="country"
							label="Country"
							options={[{ value: '', label: 'Automatic' }, ...COUNTRIES]}
							value={r.country_fixed ? r.country : ''}
							{...props}
						/>
					{/snippet}
				</Field>
			</form>
			{#if r.enrolled && !r.token}
				<button onclick={() => (moving = true)}>Move it to another machine</button>
			{/if}
			<button class="destroy" onclick={() => (leaving = true)}><Icon name="trash" />Remove the relay</button>
		</section>
	</div>
</div>

<div class="small">
	<Dialog bind:open={moving} title="Move {r.name} to another machine?">
		<div class="stack">
			<p>
				You get a command with a new code. When a machine starts with it, that one is {r.name} and the one before
				stops. It also helps when a relay has lost its keys.
			</p>
			<div class="answers">
				<button onclick={() => (moving = false)}>Cancel</button>
				<button class="primary" onclick={renew}>Make a new code</button>
			</div>
		</div>
	</Dialog>
	<Dialog bind:open={leaving} title="Remove {r.name}?">
		<div class="stack">
			<p>Players who came through it go on over another relay if there is one, and are thrown out if not.</p>
			<div class="answers">
				<button onclick={() => (leaving = false)}>Keep it</button>
				<button class="destroy" onclick={remove}>Remove the relay</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	.top {
		justify-content: space-between;
	}
	.stack {
		gap: 1rem;
	}
	h2 {
		font-size: 1.25rem;
	}
	.graphs {
		display: grid;
		align-content: start;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: 1rem;
	}
	section.panel {
		display: grid;
		gap: 0.75rem;
		padding: 1.25rem;
	}
	section.panel h2 {
		font-size: 1.125rem;
	}
	ul {
		max-height: 20rem;
		padding: 0;
		overflow-y: auto;
		list-style: none;
	}
	li {
		display: flex;
		justify-content: space-between;
		gap: 1rem;
		padding: 0.5rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.small {
		--dialog: 30rem;
	}
</style>
