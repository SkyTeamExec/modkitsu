<script lang="ts">
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Graph from '#lib/components/Graph.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Members from '#lib/components/Members.svelte';
	import Status from '#lib/components/Status.svelte';
	import TwoFactor from '#lib/components/TwoFactor.svelte';
	import { change, send, size, watch } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let command = $state('');
	let removing = $state<{ id: string; name: string } | null>(null);
	let known = $state(0);
	// The dialog closes by itself once the new node shows up.
	$effect(() => {
		if (command && data.nodes.length > known) {
			command = '';
			toast('The node is connected.');
		}
	});

	async function add() {
		known = data.nodes.length;
		const answer = await send<{ command: string }>(data.csrf, 'POST', '/v1/nodes/enrollments');
		if (answer.ok) command = answer.data.command;
	}
	const copy = () => navigator.clipboard.writeText(command).then(() => toast('Copied'));
</script>

<Head title="Your nodes" />

<div class="stack" {@attach watch(command ? 3 : 15)}>
	<a href="/servers" class="row"><Icon name="back" />Your servers</a>
	<div class="row head">
		<h1>Your nodes</h1>
		{#if data.twoFactor}<button class="primary" onclick={add}><Icon name="plus" />Add a node</button>{/if}
	</div>
	{#if !data.twoFactor}<TwoFactor />{/if}

	{#each data.nodes as n, i (n.id)}
		<section class="stack panel" aria-labelledby="node-{n.id}">
			<div class="row head">
				<h2 id="node-{n.id}">{n.name || 'Node'}</h2>
				<Status status={n.online ? 'online' : 'offline'} />
			</div>
			<p class="muted">
				{n.info?.os}
				{n.info?.arch}, {n.info?.cpus} CPUs, {size((n.info?.memory_mb ?? 0) * 2 ** 20)} memory, agent {n.info
					?.version}
			</p>
			{#if n.online && n.usage}
				<p class="muted">
					Using {Math.round(n.usage.cpu_percent ?? 0)}% CPU and {size(
						(n.usage.memory_used_mb ?? 0) * 2 ** 20
					)} memory,
					{size((n.usage.disk_free_mb ?? 0) * 2 ** 20)} of disk free.
				</p>
				{const samples = $derived(data.samples[i] ?? [])}
				<details>
					<summary>The last hour</summary>
					<div class="grid">
						<Graph
							title="Processor"
							points={samples.map((s) => ({ at: s.at, value: s.cpu_percent }))}
							limit={100}
							say={(v) => `${Math.round(v)}%`}
						/>
						<Graph
							title="Memory"
							points={samples.map((s) => ({ at: s.at, value: s.memory_mb }))}
							limit={n.info?.memory_mb}
							say={(v) => size(v * 2 ** 20)}
						/>
						<Graph
							title="Received"
							points={samples.map((s) => ({ at: s.at, value: s.received_bytes }))}
							say={(v) => `${size(v)}/s`}
						/>
						<Graph
							title="Sent"
							points={samples.map((s) => ({ at: s.at, value: s.sent_bytes }))}
							say={(v) => `${size(v)}/s`}
						/>
					</div>
				</details>
			{/if}
			<form
				class="row"
				onsubmit={(e) => {
					e.preventDefault();
					const name = new FormData(e.currentTarget).get('name');
					void change(data.csrf, 'PATCH', `/v1/nodes/${n.id}`, { name }).then(
						(done) => done && toast('Renamed')
					);
				}}
			>
				<input name="name" aria-label="Name of the node" value={n.name} required maxlength="60" />
				<button>Rename</button>
			</form>
			<label class="row">
				<input
					type="checkbox"
					role="switch"
					checked={n.maintenance}
					onchange={(e) =>
						change(data.csrf, 'PATCH', `/v1/nodes/${n.id}`, { maintenance: e.currentTarget.checked })}
				/>
				<span>Maintenance: no server can be made or started</span>
			</label>
			<details>
				<summary>People with access to every server of this node</summary>
				<div class="stack">
					<Members
						base="/v1/nodes/{n.id}/members"
						csrf={data.csrf}
						twoFactor={data.twoFactor}
						members={data.members[i] ?? []}
						names={data.names}
					/>
				</div>
			</details>
			{#if data.twoFactor}
				<div class="row"><button class="danger" onclick={() => (removing = n)}>Remove node</button></div>
			{/if}
		</section>
	{:else}
		<EmptyState title="No node yet">
			<p>
				A node is a Linux machine of yours that runs servers: a VPS, a computer at home, or WSL on Windows.
			</p>
			<p>It needs no open port, as it connects to ModKitsu by itself.</p>
		</EmptyState>
	{/each}
</div>

<Dialog bind:open={() => !!command, (v) => !v && (command = '')} title="Add a node">
	<div class="stack">
		<p>Run this on the machine, as a user who may use sudo. It works once, for a few minutes.</p>
		<pre>{command}</pre>
		<div class="row"><button class="primary" onclick={copy}><Icon name="copy" />Copy</button></div>
		<p role="status" class="muted">Waiting for the machine to connect…</p>
	</div>
</Dialog>

<Dialog bind:open={() => !!removing, (v) => !v && (removing = null)} title="Remove {removing?.name}?">
	<div class="stack">
		<p>
			ModKitsu forgets the node and its servers. Servers that run keep running and their files stay on the
			machine. To remove the agent there, run the installer again with --uninstall.
		</p>
		<div class="row">
			<button
				class="danger"
				onclick={async () =>
					(await change(data.csrf, 'DELETE', `/v1/nodes/${removing!.id}`)) && (removing = null)}
			>
				Remove
			</button>
			<button onclick={() => (removing = null)}>Keep it</button>
		</div>
	</div>
</Dialog>

<style>
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(15rem, 100%), 1fr));
		gap: 1rem;
		margin-top: 0.75rem;
	}
	pre {
		padding: 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius);
		white-space: pre-wrap;
		word-break: break-all;
	}
	input[name='name'] {
		flex: 1;
		max-width: 20rem;
	}
</style>
