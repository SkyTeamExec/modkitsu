<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import Copy from '#lib/components/Copy.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Status from '#lib/components/Status.svelte';
	import Table from '#lib/components/Table.svelte';
	import { change, send, watch } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let adding = $state(false);
	let command = $state('');
	let leaving = $state<(typeof data.relays)[number] | null>(null);

	async function add(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const body = Object.fromEntries(form);
		const answer = await send<{ token: string }>(data.csrf, 'POST', '/v1/admin/fleet/relays', body);
		if (!answer.ok) return;
		const port = String(form.get('address')).split(':').at(-1);
		command = [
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
		A relay carries players to servers that no port was opened for. New players go to the least busy one.
	</p>
	<button class="primary" onclick={() => (adding = true)}><Icon name="plus" />Add a relay</button>
</div>

{#if data.relays.length}
	<Table
		caption="Relays"
		columns={['Name', 'Address', 'Status', 'Nodes', 'Players', 'Takes new players', '']}
		items={data.relays}
	>
		{#snippet row(r)}
			<td>
				{r.name}{#if r.region}<span class="muted region">{r.region}</span>{/if}
			</td>
			<td data-label="Address">{r.address}</td>
			<td data-label="Status">
				{#if r.enrolled}<Status status={r.online ? 'online' : 'offline'} />{:else}Waiting for its first start{/if}
			</td>
			<td data-label="Nodes">{r.nodes}</td>
			<td data-label="Players">{r.players}</td>
			<td data-label="Takes new players">
				<input
					type="checkbox"
					role="switch"
					aria-label="{r.name} takes new players"
					checked={!r.draining}
					onchange={async (e) => {
						const draining = !e.currentTarget.checked;
						if (await change(data.csrf, 'PATCH', `/v1/admin/fleet/relays/${r.id}`, { draining }))
							toast(draining ? `${r.name} takes no new players` : `${r.name} takes new players`);
						else e.currentTarget.checked = draining;
					}}
				/>
			</td>
			<td>
				<button onclick={() => (leaving = r)}>Remove<span class="visually-hidden"> {r.name}</span></button>
			</td>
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
				<p>Run this on the machine of the relay within an hour. The token works once.</p>
				<pre>{command}</pre>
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
				<Field label="Region">
					{#snippet control(props)}<input name="region" maxlength="60" {...props} />{/snippet}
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

<div class="small">
	<Dialog bind:open={() => !!leaving, (v) => !v && (leaving = null)} title="Remove {leaving?.name}?">
		<div class="stack">
			<p>Players who are connected through it are thrown out. They can join again through another relay.</p>
			<div class="answers">
				<button onclick={() => (leaving = null)}>Keep it</button>
				<button
					class="destroy"
					onclick={async () =>
						(await change(data.csrf, 'DELETE', `/v1/admin/fleet/relays/${leaving!.id}`)) && (leaving = null)}
				>
					Remove the relay
				</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	.top {
		justify-content: space-between;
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
		word-break: break-all;
	}
	.wide {
		--dialog: 44rem;
	}
	.small {
		--dialog: 30rem;
	}
</style>
