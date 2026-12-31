<script lang="ts">
	import Facts from '#lib/components/Facts.svelte';
	import Graph from '#lib/components/Graph.svelte';
	import Join from '#lib/components/Join.svelte';
	import Players from '#lib/components/Players.svelte';
	import { hour, now } from '#lib/beats.svelte.ts';
	import { formatDate } from '#lib/content.ts';
	import { cores, size, software } from '#lib/fleet.ts';
	import { unescape } from '#lib/properties.ts';

	let { data } = $props();
	let s = $derived(now(data.server));
	let samples = $derived(data.samples && hour(s.id, data.samples));
	const RUNTIMES: Record<string, string> = { native: 'systemd', podman: 'Podman', docker: 'Docker' };
	/** Known to whoever may see the node. */
	let disk = $derived(data.node && now(data.node).usage);
	let last = $derived(samples?.at(-1));
	let set = $derived(s.properties);
</script>

<div class={{ split: samples || data.page }}>
	<div class="stack">
		{#if data.page}
			{const p = $derived(now(data.page))}
			<Players
				players={p.players}
				most={p.players_most}
				names={p.player_names}
				microsoft={p.online_mode}
				running={p.running}
			/>
		{/if}
		{#if samples}
			<section class="stack" aria-labelledby="usage">
				<h2 id="usage">The last hour</h2>
				<div class="graphs">
					<Graph
						title={s.cpu_percent
							? `Processor, of ${cores(s.cpu_percent)}`
							: 'Processor, where 100% is one core'}
						points={samples.map((x) => ({ at: x.at, value: x.cpu_percent }))}
						limit={s.cpu_percent || 100}
						say={(v) => `${Math.round(v)}%`}
					/>
					<Graph
						title="Memory, of {size(s.memory_mb * 2 ** 20)}"
						points={samples.map((x) => ({ at: x.at, value: x.memory_mb }))}
						limit={s.memory_mb}
						say={(v) => size(v * 2 ** 20)}
					/>
					<Graph
						title="Storage{s.disk_mb || disk?.disk_total_mb
							? `, of ${size((s.disk_mb || disk?.disk_total_mb || 0) * 2 ** 20)}`
							: ', with worlds and every file'}"
						points={samples.map((x) => ({ at: x.at, value: x.disk_mb }))}
						limit={s.disk_mb || disk?.disk_total_mb}
						say={(v) => size(v * 2 ** 20)}
						note={disk && !s.disk_mb
							? `${size((disk.disk_free_mb ?? 0) * 2 ** 20)} free on the machine`
							: undefined}
					/>
					{#if last?.received_total !== undefined}
						<Graph
							title="Received from the network"
							points={samples.map((x) => ({ at: x.at, value: x.received_bytes }))}
							say={(v) => `${size(v)}/s`}
							note="{size(last.received_total)} since it started"
						/>
						<Graph
							title="Sent to the network"
							points={samples.map((x) => ({ at: x.at, value: x.sent_bytes }))}
							say={(v) => `${size(v)}/s`}
							note="{size(last.sent_total ?? 0)} since it started"
						/>
					{/if}
				</div>
			</section>
		{/if}
	</div>
	<div class="stack">
		{#if s.relay && s.permissions?.includes('join')}
			<Join server={s} />
		{:else if !s.relay}
			<section class="panel join" aria-labelledby="join">
				<h2 id="join">Join</h2>
				{#if s.port === 25565}
					<p>
						Players type the address of the machine {data.node?.name ?? ''} into Minecraft, without a port.
					</p>
				{:else}
					<p>
						Players type the address of the machine {data.node?.name ?? ''} into Minecraft, followed by
						<code>:{s.port}</code>.
					</p>
				{/if}
				<p class="muted">
					The firewall of the machine must let port {s.port} through: TCP, and UDP too for voice chat.
				</p>
			</section>
		{/if}
		<Facts
			title="About this server"
			facts={[
				['Software', software(s)],
				...(s.build ? ([['Build', s.build]] as [string, string][]) : []),
				['Message of the day', set.motd ? unescape(set.motd) : 'The default'],
				['Most players', set['max-players'] ?? '20'],
				['Kept apart by', RUNTIMES[s.runtime] ?? s.runtime],
				['After a crash', s.auto_restart ? 'Starts again' : 'Stays off'],
				['Made on', formatDate(s.created_at)]
			]}
		/>
	</div>
</div>

<style>
	.graphs {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.stack {
		gap: 1rem;
	}
	.join {
		display: grid;
		gap: 0.6rem;
		padding: 1.25rem;
	}
	.muted {
		font-size: var(--small);
	}
</style>
