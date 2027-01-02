<script lang="ts">
	import Copy from '#lib/components/Copy.svelte';
	import Facts from '#lib/components/Facts.svelte';
	import Graph from '#lib/components/Graph.svelte';
	import HostIcon from '#lib/components/HostIcon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Status from '#lib/components/Status.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { hour, now } from '#lib/beats.svelte.ts';
	import { formatAgo, formatDate } from '#lib/content.ts';
	import { cores, send, size, software } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let n = $derived(now(data.node));
	let samples = $derived(hour(n.id, data.samples));
	let updating = $state(false);

	async function update() {
		updating = true;
		if ((await send(data.csrf, 'POST', `/v1/nodes/${n.id}/update`)).ok)
			toast('The agent is updating. Its new version shows here in a minute.');
		else updating = false;
	}
	const mb = (value: number | undefined) => size((value ?? 0) * 2 ** 20);
	let given = $derived([
		['Memory', n.allocated.memory_mb, n.info?.memory_mb ?? 0, mb],
		['Processor', n.allocated.cpu_percent, 100 * (n.info?.cpus ?? 0), cores],
		['Storage', n.allocated.disk_mb, n.usage?.disk_total_mb ?? 0, mb]
	] as [string, number, number, (v: number) => string][]);
	const since = (bytes: number | undefined) =>
		bytes ? `${size(bytes)} since the machine started` : undefined;
	const of = (key: Exclude<keyof (typeof data.samples)[number], 'at' | `${string}_total`>) =>
		samples.map((s) => ({ at: s.at, value: s[key] }));
</script>

{#if n.update?.button}
	<Notice>
		<div class="update">
			<p>
				<strong>Agent v{n.update.version} is available.</strong> This node runs v{n.info?.version}. Servers
				keep running and players stay connected.
				{#if !n.online}It can be updated when the node is online.{:else if n.auto_update}It updates by itself.{/if}
			</p>
			<button class="primary" disabled={updating || !n.online} onclick={update}>
				<Icon name="download" />{updating ? 'Updating…' : 'Update now'}
			</button>
		</div>
	</Notice>
{:else if n.update?.command}
	<Notice>
		<div class="update">
			<p>
				<strong>Update the agent of this node.</strong> Run this on the machine, as a user who may use sudo. Your
				servers keep running meanwhile.
			</p>
			<pre>{n.update.command}</pre>
			<Copy text={n.update.command} what="Command" label="Copy the command" />
		</div>
	</Notice>
{/if}
<div class="split">
	<section class="stack" aria-labelledby="usage">
		<h2 id="usage">The last hour</h2>
		<div class="graphs">
			<Graph title="Processor" points={of('cpu_percent')} limit={100} say={(v) => `${Math.round(v)}%`} />
			<Graph
				title="Memory, of {mb(n.info?.memory_mb)}"
				points={of('memory_mb')}
				limit={n.info?.memory_mb}
				say={mb}
			/>
			<Graph
				title="Disk, of {mb(n.usage?.disk_total_mb)}"
				points={of('disk_mb')}
				limit={n.usage?.disk_total_mb}
				say={mb}
				note={n.usage ? `${mb(n.usage.disk_free_mb)} free` : undefined}
			/>
			<Graph title="Read from disk" points={of('read_bytes')} say={(v) => `${size(v)}/s`} />
			<Graph title="Written to disk" points={of('written_bytes')} say={(v) => `${size(v)}/s`} />
			<Graph
				title="Received from the network"
				points={of('received_bytes')}
				say={(v) => `${size(v)}/s`}
				note={since(n.usage?.received_total)}
			/>
			<Graph
				title="Sent to the network"
				points={of('sent_bytes')}
				say={(v) => `${size(v)}/s`}
				note={since(n.usage?.sent_total)}
			/>
		</div>
	</section>
	<div class="stack">
		<section class="panel" aria-labelledby="servers">
			<h2 id="servers">Servers on it</h2>
			<ul>
				{#each data.servers.map(now) as s (s.id)}
					<li>
						<HostIcon loader={s.loader} />
						<div>
							<a class="title" href="/servers/{s.id}">{s.name}</a>
							<span class="muted">{software(s)}</span>
						</div>
						<Status status={s.status} />
					</li>
				{:else}
					<li class="muted">No server runs here yet.</li>
				{/each}
			</ul>
		</section>
		<section class="panel" aria-labelledby="given">
			<h2 id="given">Given to servers</h2>
			<dl>
				{#each given as [what, has, of, say] (what)}
					<div>
						<dt>{what}</dt>
						<dd>{say(has)} of {say(of)}</dd>
						<dd class={['bar', has > of && 'over']} aria-hidden="true">
							<i style:width="{Math.min(100, (has / of) * 100 || 0)}%"></i>
						</dd>
					</div>
				{/each}
			</dl>
			<p class="muted">
				Servers without an amount of their own share the processor and storage that is left.
			</p>
		</section>
		<Facts
			title="About this machine"
			facts={[
				['System', `${n.info?.os ?? 'Not known'} ${n.info?.arch ?? ''}`],
				['Can run servers with', (n.info?.runtimes ?? []).join(', ')],
				[
					'Agent',
					!n.info?.version
						? 'Not known'
						: n.update && !n.update.command && !n.update.button
							? `v${n.info.version}, updates itself to v${n.update.version}`
							: `v${n.info.version}`
				],
				...(n.location ? ([['Place', n.location]] as [string, string][]) : []),
				...(!n.online && n.last_seen_at
					? ([['Last seen', formatAgo(n.last_seen_at)]] as [string, string][])
					: []),
				['Added on', formatDate(n.created_at)]
			]}
		/>
	</div>
</div>

<style>
	.update {
		display: grid;
		justify-items: start;
		gap: 0.75rem;
	}
	pre {
		max-width: 100%;
		white-space: pre-wrap;
		word-break: break-all;
	}
	.stack {
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.graphs {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: 1rem;
	}
	.panel {
		display: grid;
		gap: 0.5rem;
		padding: 1.25rem;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		--size: 2.5rem;
		display: flex;
		align-items: center;
		gap: 0.75rem;
		padding: 0.5rem 0;
	}
	li div {
		display: grid;
		flex: 1;
		min-width: 0;
	}
	.panel .muted {
		font-size: var(--small);
	}
	dl {
		display: grid;
		gap: 0.9rem;
		margin: 0;
	}
	dl div {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 0.35rem 1rem;
	}
	dt {
		font-weight: 500;
	}
	dd {
		margin: 0;
		font-variant-numeric: tabular-nums;
	}
	.bar {
		grid-column: 1 / -1;
		overflow: hidden;
		height: 0.4rem;
		border-radius: 1rem;
		background: var(--line);
	}
	.bar i {
		display: block;
		height: 100%;
		border-radius: inherit;
		background: var(--accent);
	}
	.over i {
		background: var(--bad);
	}
</style>
