<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Select from '#lib/components/Select.svelte';
	import Table from '#lib/components/Table.svelte';
	import TwoFactor from '#lib/components/TwoFactor.svelte';
	import { formatAgo } from '#lib/content.ts';
	import { change, size, software, watch } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let s = $derived(data.server);
	let may = $derived(new Set(s.permissions ?? []));
	let rule = $derived(s.snapshots);
	let list = $derived(data.list);
	let up = $derived(['starting', 'running', 'stopping'].includes(s.status));
	let base = $derived(`/v1/servers/${s.id}/snapshots`);
	type Shot = NonNullable<typeof list>['items'][number];
	let asked = $state.raw<{ what: 'make' | 'restore' | 'delete'; shot?: Shot } | null>(null);
	let auto = $derived(!!rule);

	const HOURS = [1, 2, 3, 4, 6, 8, 12, 24, 48, 72, 168];
	const every = (h: number) =>
		h === 1
			? 'Every hour'
			: h === 24
				? 'Every day'
				: h === 168
					? 'Every week'
					: h % 24
						? `Every ${h} hours`
						: `Every ${h / 24} days`;
	const WHAT = [
		{ value: '', label: 'The whole server' },
		{ value: 'worlds', label: 'Only the worlds' }
	];
	/** "paper 1.21.4", as the node keeps it. */
	const named = (text: string) => {
		const [loader = '', game_version = ''] = text.split(' ');
		return loader ? software({ loader, game_version }) : 'Not known';
	};
	const when = (at: string) => new Date(at).toLocaleString('en', { dateStyle: 'medium', timeStyle: 'short' });
	/** A moment as the field wants it, in the time of whoever looks. */
	const local = (at: Date) =>
		new Date(at.getTime() - at.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const from = String(form.get('from') ?? '');
		const snapshots = {
			every_hours: auto ? Number(form.get('every')) : 0,
			from: (from ? new Date(from) : new Date()).toISOString(),
			keep: Number(form.get('keep') ?? 1),
			worlds_only: form.get('what') === 'worlds'
		};
		if (await change(data.csrf, 'PATCH', `/v1/servers/${s.id}`, { snapshots }))
			toast(auto ? 'Saved. The node makes them from now on.' : 'Automatic snapshots are off.');
	}
	async function confirm(e: SubmitEvent) {
		e.preventDefault();
		const { what, shot } = asked!;
		const worlds_only = new FormData(e.currentTarget as HTMLFormElement).get('what') === 'worlds';
		const at = `${base}/${shot?.name}`;
		const done =
			what === 'make'
				? await change(data.csrf, 'POST', base, { worlds_only })
				: what === 'restore'
					? await change(data.csrf, 'POST', `${at}/restore`)
					: await change(data.csrf, 'DELETE', at);
		if (done) asked = null;
	}
</script>

{#if list?.doing}<span hidden {@attach watch(3)}></span>{/if}

<div class="stack">
	<section class="stack" aria-labelledby="snapshots">
		<div class="row top">
			<div>
				<h2 id="snapshots">Snapshots</h2>
				<p class="muted">Copies of this server on your own machine. ModKitsu does not keep them.</p>
			</div>
			{#if list}
				<button class="primary" disabled={!!list.doing} onclick={() => (asked = { what: 'make' })}>
					<Icon name="plus" />Make a snapshot
				</button>
			{/if}
		</div>
		{#if !list}
			<Notice tone="bad"><p>{data.problem}</p></Notice>
			<div class="row"><button onclick={() => refreshAll()}>Try again</button></div>
		{:else}
			<div role="status">
				{#if list.doing}
					<Notice>
						<p>
							{list.doing === 'restore'
								? 'A snapshot is being put back. The server cannot start until that is done.'
								: 'A snapshot is being made. The server can go on running.'}
						</p>
					</Notice>
				{/if}
			</div>
			{#if list.failed}<Notice tone="bad"><p>The last one did not work: {list.failed}</p></Notice>{/if}
			{#if !data.twoFactor}<TwoFactor />{/if}
			{#if list.items.length}
				<Table caption="Snapshots" columns={['Made', 'What', 'Software', 'Size', '']} items={list.items}>
					{#snippet row(shot)}
						<td>
							<time datetime={shot.at}>{when(shot.at)}</time>
							<span class="muted ago">{formatAgo(shot.at)}</span>
						</td>
						<td data-label="What">
							{shot.worlds_only ? 'Worlds' : 'Whole server'}
							{#if shot.auto}<Badge>Automatic</Badge>{/if}
						</td>
						<td data-label="Software">{named(shot.software)}</td>
						<td data-label="Size">{size(shot.size)}</td>
						<td>
							<div class="does">
								{#if may.has('backup.restore') && data.twoFactor}
									<button
										class="danger"
										disabled={!!list.doing}
										onclick={() => (asked = { what: 'restore', shot })}
									>
										<Icon name="history" />Restore<span class="visually-hidden"> {when(shot.at)}</span>
									</button>
								{/if}
								{#if may.has('backup.download')}
									<a
										class="button quiet"
										href="{base}/{shot.name}/content"
										download="{s.name} {shot.name}.zip"
										aria-label="Download {when(shot.at)}"
										data-tip="Download"
									>
										<Icon name="download" />
									</a>
								{/if}
								{#if may.has('backup.delete') && data.twoFactor}
									<button
										class="quiet danger"
										aria-label="Delete {when(shot.at)}"
										data-tip="Delete"
										onclick={() => (asked = { what: 'delete', shot })}
									>
										<Icon name="trash" />
									</button>
								{/if}
							</div>
						</td>
					{/snippet}
				</Table>
			{:else if !list.doing}
				<EmptyState title="No snapshot yet">
					<p>Make one before you change something big, or let the node make them on a schedule.</p>
				</EmptyState>
			{/if}
			<p class="muted where">
				{size(list.free)} free on that disk. They are in <code>{list.folder}</code> on the machine.
			</p>
		{/if}
	</section>

	{#if may.has('startup')}
		{#key s.id}
			<form class="panel" onsubmit={save}>
				<label class="switch">
					<span>
						<strong>Automatic snapshots</strong>
						<span class="muted">
							The node makes them on a schedule, also while ModKitsu cannot be reached.
						</span>
					</span>
					<input type="checkbox" role="switch" bind:checked={auto} />
				</label>
				{#if auto}
					<div class="fields">
						<Field label="How often">
							{#snippet control(props)}
								<Select
									name="every"
									label="How often"
									value={String(rule?.every_hours ?? 24)}
									options={[...new Set([...HOURS, rule?.every_hours ?? 24])]
										.sort((a, b) => a - b)
										.map((h) => ({ value: String(h), label: every(h) }))}
									{...props}
								/>
							{/snippet}
						</Field>
						<Field label="Starting from">
							{#snippet control(props)}
								<input
									name="from"
									type="datetime-local"
									required
									{...props}
									{@attach (field: HTMLInputElement) => {
										const next = new Date();
										next.setHours(24 + 4, 0, 0, 0);
										field.value = local(rule ? new Date(rule.from) : next);
									}}
								/>
							{/snippet}
						</Field>
						<Field label="What">
							{#snippet control(props)}
								<Select
									name="what"
									label="What"
									value={rule?.worlds_only ? 'worlds' : ''}
									options={WHAT}
									{...props}
								/>
							{/snippet}
						</Field>
						<Field label="How many to keep" hint="The oldest goes first. Those you make yourself stay.">
							{#snippet control(props)}
								<input
									name="keep"
									type="number"
									min="1"
									max="100"
									required
									value={rule?.keep ?? 7}
									{...props}
								/>
							{/snippet}
						</Field>
					</div>
				{/if}
				{#if auto || rule}
					<div class="answers"><button class="primary">Save schedule</button></div>
				{/if}
			</form>
		{/key}
	{/if}
</div>

<div class="small">
	<Dialog
		bind:open={() => !!asked, (v) => !v && (asked = null)}
		title={asked?.what === 'restore'
			? 'Restore this snapshot?'
			: asked?.what === 'delete'
				? 'Delete this snapshot?'
				: 'Make a snapshot'}
	>
		{#if asked}
			<form class="stack" onsubmit={confirm}>
				{#if asked.what === 'make'}
					<Field
						label="What"
						hint="Players can go on playing. The game stops writing its worlds for a moment meanwhile."
					>
						{#snippet control(props)}<Select name="what" label="What" options={WHAT} {...props} />{/snippet}
					</Field>
				{:else if asked.what === 'restore'}
					<p>
						{asked.shot!.worlds_only ? 'The worlds go' : 'The whole server goes'} back to {when(
							asked.shot!.at
						)}. What changed since then is lost.
					</p>
					{#if up}<Notice><p>Stop the server first.</p></Notice>{/if}
				{:else}
					<p>The copy of {when(asked.shot!.at)} is removed from the machine for good.</p>
				{/if}
				<div class="answers">
					<button type="button" onclick={() => (asked = null)}>Cancel</button>
					<button
						class={asked.what === 'make' ? 'primary' : 'destroy'}
						disabled={asked.what === 'restore' && up}
					>
						{asked.what === 'make' ? 'Make it' : asked.what === 'restore' ? 'Restore' : 'Delete'}
					</button>
				</div>
			</form>
		{/if}
	</Dialog>
</div>

<style>
	section.stack {
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.top {
		justify-content: space-between;
	}
	[role='status']:empty {
		display: none;
	}
	.ago {
		display: block;
		font-size: var(--small);
	}
	.does {
		display: flex;
		justify-content: flex-end;
		gap: 0.25rem;
	}
	.where {
		font-size: var(--small);
		overflow-wrap: anywhere;
	}
	form.panel {
		display: grid;
		gap: 1.25rem;
	}
	.fields {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
		gap: 1rem 1.25rem;
	}
	.switch {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1.5rem;
		cursor: pointer;
	}
	.switch strong {
		display: block;
		font-weight: 500;
	}
	.switch .muted {
		font-size: var(--small);
	}
	.switch input {
		flex: none;
	}
	.small {
		--dialog: 30rem;
	}
</style>
