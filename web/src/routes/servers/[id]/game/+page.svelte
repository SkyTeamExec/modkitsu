<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Select from '#lib/components/Select.svelte';
	import { change, send } from '#lib/fleet.ts';
	import { DEFAULTS, escape, managed, settingsOf } from '#lib/properties.ts';
	import type { Setting } from '#lib/properties.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let s = $derived(data.server);
	let may = $derived(new Set(s.permissions ?? []));
	let up = $derived(['starting', 'running'].includes(s.status));
	/** What was changed here and is not saved. */
	let edits = $state<Record<string, string>>({});
	let count = $derived(Object.keys(edits).length);
	let round = $state(0);
	let busy = $state(false);
	let query = $state('');
	/** The node writes the file a moment after it was saved, so until then this is what it says. */
	let saved = $state<Record<string, string>>({});
	const was = (key: string) => saved[key] ?? data.values[key] ?? DEFAULTS[key] ?? '';
	const now = (key: string) => edits[key] ?? was(key);
	let settings = $derived(settingsOf(data.values));
	let found = $derived(
		settings.filter((one) =>
			`${one.label} ${one.key} ${one.key.replaceAll('-', ' ')} ${one.hint ?? ''}`
				.toLowerCase()
				.includes(query.trim().toLowerCase())
		)
	);
	let groups = $derived([...new Set(found.map((one) => one.at))]);

	function edit(e: Event) {
		const input = e.target as HTMLInputElement;
		if (!settings.some((one) => one.key === input.name)) return;
		const value = input.type === 'checkbox' ? String(input.checked) : input.value;
		if (value === was(input.name)) delete edits[input.name];
		else edits[input.name] = value;
	}
	function discard() {
		edits = {};
		round++;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy || !count) return;
		const again = (e.submitter as HTMLButtonElement | null)?.value === 'restart';
		busy = true;
		// What was set here before and then changed in the file stays as the file has it.
		const properties: Record<string, string> = {};
		for (const key of [...Object.keys(s.properties), ...Object.keys(edits)])
			if (!managed(key)) properties[key] = escape(now(key));
		const kept = $state.snapshot(edits);
		if ((await send(data.csrf, 'PATCH', `/v1/servers/${s.id}`, { properties })).ok) {
			if (again) await change(data.csrf, 'POST', `/v1/servers/${s.id}/power`, { action: 'restart' });
			saved = { ...saved, ...kept };
			edits = {};
			toast(again ? 'Saved. The server restarts.' : up ? 'Saved. It counts from the next start.' : 'Saved.');
		}
		busy = false;
	}

	let warned = 0;
	beforeNavigate(({ cancel, willUnload }) => {
		if (!count || busy) return;
		if (willUnload) return cancel();
		// Not confirm(): the window of the launcher has none on macOS, and nobody could leave.
		if (Date.now() - warned < 8000) return;
		warned = Date.now();
		cancel();
		toast('Your changes are not saved. Do that again to leave without them.');
	});
</script>

{#snippet control(one: Setting)}
	{const id = $derived(`set-${one.key}`)}
	{const more = $derived(one.hint ? { 'aria-describedby': `${id}-hint` } : {})}
	{#if 'yes' in one}
		<input {id} type="checkbox" role="switch" name={one.key} checked={now(one.key) === 'true'} {...more} />
	{:else if 'options' in one}
		{const own = $derived(now(one.key))}
		<Select
			{id}
			name={one.key}
			label={one.label}
			value={own}
			options={[
				...one.options.map(([value, label]) => ({ value, label })),
				...(one.options.some(([value]) => value === own) ? [] : [{ value: own, label: own || 'Not set' }])
			]}
			{...more}
		/>
	{:else if 'text' in one}
		<input {id} name={one.key} maxlength={one.text} value={now(one.key)} autocomplete="off" {...more} />
	{:else}
		<span class="number">
			<input
				{id}
				type="number"
				name={one.key}
				min={one.min}
				max={one.max}
				step="1"
				required
				value={now(one.key)}
				{...more}
			/>
			{#if one.unit}<span class="muted">{one.unit}</span>{/if}
		</span>
	{/if}
{/snippet}

{#if !may.has('startup')}
	<p class="muted">Your role does not allow changing settings.</p>
{:else}
	<form class="stack" onsubmit={save} oninput={edit} onchange={edit}>
		{#if !data.read}
			<Notice>
				<p>
					The settings on the node cannot be read right now, so only those set here are shown. All of them are
					there once the server has started and its node is online.
				</p>
			</Notice>
		{/if}
		<label class="search">
			<Icon name="search" />
			<input type="search" placeholder="Find a setting" aria-label="Find a setting" bind:value={query} />
		</label>
		{#if now('online-mode') === 'false' && s.relay}
			<Notice>
				<p>
					Accounts are not checked: whoever can join may play under any name, also yours. A login plugin
					prevents that.
				</p>
			</Notice>
		{/if}
		{#key round}
			{#each groups as group (group)}
				<section class="panel" aria-labelledby="at-{group}">
					<h2 id="at-{group}">{group}</h2>
					<ul>
						{#each found.filter((one) => one.at === group) as one (one.key)}
							<li class={{ wide: 'text' in one, changed: one.key in edits }}>
								<div>
									<label for="set-{one.key}">{one.label}</label>
									{#if one.hint}<p id="set-{one.key}-hint" class="muted">{one.hint}</p>{/if}
								</div>
								{@render control(one)}
							</li>
						{/each}
					</ul>
				</section>
			{:else}
				<EmptyState title="No setting like that">
					<p>Try another word, or the name it has in server.properties.</p>
				</EmptyState>
			{/each}
		{/key}
		<p class="muted">
			These are the settings of this version of the game, from its server.properties. ModKitsu sets the port
			itself and leaves RCON off.
		</p>
		{#if count}
			<div class="bar panel" role="status">
				<strong>{count} {count === 1 ? 'change' : 'changes'} not saved</strong>
				<div class="row">
					<button class="danger" type="button" onclick={discard}>Discard</button>
					{#if up && may.has('power')}
						<button value="save" disabled={busy}>Save</button>
						<button class="primary" value="restart" disabled={busy}>
							<Icon name="history" />Save and restart
						</button>
					{:else}
						<button class="primary" value="save" disabled={busy}>Save</button>
					{/if}
				</div>
			</div>
		{/if}
	</form>
{/if}

<style>
	h2 {
		font-size: 1.125rem;
	}
	.search {
		position: relative;
		display: grid;
		align-items: center;
	}
	.search :global(svg) {
		position: absolute;
		inset-inline-start: 0.9rem;
		color: var(--ink-2);
		pointer-events: none;
	}
	.search input {
		padding-inline-start: 2.6rem;
	}
	ul {
		display: grid;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(0, 16rem);
		gap: 0.5rem 1.5rem;
		align-items: center;
		padding: 0.9rem 0;
		border-top: 1px solid var(--line);
	}
	li:first-child {
		border-top: 0;
	}
	li.wide {
		grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
	}
	li > :global([role='switch']) {
		justify-self: end;
	}
	li label {
		font-weight: 500;
		overflow-wrap: anywhere;
	}
	.changed label::after {
		content: '';
		display: inline-block;
		width: 0.5rem;
		height: 0.5rem;
		margin-inline-start: 0.5rem;
		border-radius: 50%;
		background: var(--accent);
	}
	.muted {
		font-size: var(--small);
	}
	.number {
		display: flex;
		align-items: center;
		gap: 0.6rem;
	}
	.number input {
		flex: 1;
		min-width: 0;
	}
	.bar {
		position: sticky;
		bottom: 1rem;
		z-index: 2;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		/* The fox walks in the other corner. */
		gap: 0.75rem 1.5rem;
		padding: 0.75rem 1rem;
		border-color: var(--accent);
	}
	@media (max-width: 63.99rem) {
		/* Above the navigation. */
		.bar {
			bottom: calc(5rem + env(safe-area-inset-bottom));
		}
	}
	@media (max-width: 40rem) {
		li:not(:has(> [role='switch'])),
		li.wide {
			grid-template-columns: minmax(0, 1fr);
		}
		li:has(> [role='switch']) {
			grid-template-columns: minmax(0, 1fr) auto;
		}
	}
</style>
