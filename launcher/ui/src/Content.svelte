<script lang="ts" module>
	/** Files that no site knew, so that it is not asked again at every visit. */
	const asked = new Set<string>();
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance, type Item, type Kind, type Update } from './api.ts';
	import Face from './Face.svelte';
	import { act, app, go, keep } from './state.svelte.ts';
	import { CONTENT, SITES } from './words.ts';
	// Without a loader there are no mods.
	let { instance, kind = $bindable() }: { instance: Instance; kind: Kind } = $props();

	const kinds = ['mod', 'resourcepack', 'shader'] as const;
	let id = $derived(instance.id);
	let words = $state('');
	let updates = $state<Update[]>([]);
	let all = $derived(instance.items.filter((i) => i.kind === kind));
	let shown = $derived(all.filter((i) => i.title.toLowerCase().includes(words.trim().toLowerCase())));
	let on = $derived(id in app.games);
	let noMods = $derived(kind === 'mod' && instance.loader === 'vanilla');
	const newer = (item: Item) => updates.find((u) => u.file === item.file);

	async function look() {
		// Without a connection there is nothing to say.
		updates = await api.updates({ id }).catch(() => []);
	}
	$effect(() => void look());
	// Somebody may have put files into its folders by hand.
	$effect(() => {
		const unknown = instance.items.filter((i) => !i.source && !asked.has(i.sha512));
		if (!unknown.length) return;
		untrack(() =>
			api.recognise({ id }).then(
				(now) => {
					for (const { sha512 } of unknown) asked.add(sha512);
					keep(now);
					void look();
				},
				// Without a connection they stay what they are until the next visit.
				() => {}
			)
		);
	});

	const update = (files?: string[]) =>
		act(`update ${id}`, async () => {
			keep(await api.update({ id, ...(files && { files }) }));
			await look();
			toast(files ? 'Updated' : 'Everything is updated');
		});
	const flip = (item: Item) =>
		act(`item ${item.file}`, async () =>
			keep(await api.switch({ id, kind: item.kind, file: item.file, on: !item.on }))
		);
	const pin = (item: Item) =>
		act(`item ${item.file}`, async () => {
			keep(await api.pin({ id, kind: item.kind, file: item.file, pinned: !item.pinned }));
			await look();
			toast(item.pinned ? `${item.title} is updated again` : `${item.title} stays at this version`);
		});
	const remove = (item: Item) =>
		act(`item ${item.file}`, async () => {
			keep(await api.remove({ id, kind: item.kind, file: item.file }));
			toast(`${item.title} removed`);
		});
	const addFiles = () =>
		act('files', async () => {
			const now = await api.addFiles({ id, kind });
			if (now) keep(now);
		});
</script>

{#snippet ways()}
	<div class="row">
		<button type="button" class="primary" onclick={() => go({ page: 'discover', kind, into: id })}>
			<Icon name="plus" />Add {CONTENT[kind].many.toLowerCase()}
		</button>
		<button
			type="button"
			disabled={app.busy.files || on}
			title="You can also drop files on this page"
			onclick={addFiles}
		>
			From a file
		</button>
	</div>
{/snippet}

<div class="bar">
	<div class="picks" role="group" aria-label="Kind">
		{#each kinds as value (value)}
			<label><input type="radio" name="content" {value} bind:group={kind} />{CONTENT[value].many}</label>
		{/each}
	</div>
	{#if all.length}{@render ways()}{/if}
</div>
{#if on}<p class="panel note" role="status">The game is on. Close it to change its files.</p>{/if}
{#if noMods && !all.length}
	<EmptyState title="Mods need a loader">
		<p>
			This instance is Minecraft as it is. Choose Fabric, NeoForge, Forge or Quilt in its options to use mods.
		</p>
	</EmptyState>
{:else if !all.length}
	<EmptyState title="No {CONTENT[kind].many.toLowerCase()} yet">
		<p>What a project needs to work comes along by itself.</p>
		{@render ways()}
	</EmptyState>
{:else}
	<div class="bar">
		<input type="search" bind:value={words} aria-label="Find in this list" placeholder="Find in this list" />
		{#if updates.length}
			<button type="button" disabled={app.busy[`update ${id}`] || on} onclick={() => update()}>
				<Icon name="download" />Update all ({updates.length})
			</button>
		{/if}
	</div>
	<ul>
		{#each shown as item (item.file)}
			{const next = $derived(newer(item))}
			{const waits = $derived(!!app.busy[`item ${item.file}`] || on)}
			<li class={{ off: !item.on }}>
				<Face src={item.icon} icon={item.kind} size="small" />
				<div class="name">
					{#if item.source && item.project}
						{const { source, project } = $derived({ source: item.source, project: item.project })}
						<button
							type="button"
							class="title"
							onclick={() => go({ page: 'project', source, id: project, into: id })}
						>
							{item.title}
						</button>
					{:else}<span class="title">{item.title}</span>{/if}
					<span class="muted">
						{item.source ? `${item.number}, from ${SITES[item.source]}` : 'Your own file'}{item.pinned
							? ', kept at this version'
							: ''}
					</span>
				</div>
				{#if next}
					<button
						type="button"
						disabled={app.busy[`update ${id}`] || on}
						title="To {next.release.number}"
						onclick={() => update([item.file])}
						aria-label="Update {item.title} to {next.release.number}"
					>
						Update
					</button>
				{/if}
				{#if item.source}
					<button
						type="button"
						class={['quiet', { pinned: item.pinned }]}
						disabled={waits}
						aria-pressed={item.pinned}
						title={item.pinned ? 'Kept at this version' : 'Keep at this version'}
						aria-label="Keep {item.title} at this version"
						onclick={() => pin(item)}
					>
						<Icon name="lock" />
					</button>
				{/if}
				<input
					type="checkbox"
					role="switch"
					checked={item.on}
					disabled={waits}
					aria-label="{item.title} is on"
					onchange={() => flip(item)}
				/>
				<button
					type="button"
					class="quiet danger"
					disabled={waits}
					title="Remove"
					aria-label="Remove {item.title}"
					onclick={() => remove(item)}
				>
					<Icon name="trash" />
				</button>
			</li>
		{:else}
			<li>Nothing here is called “{words.trim()}”.</li>
		{/each}
	</ul>
{/if}

<style>
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
	}
	.bar input[type='search'] {
		flex: 1 1 14rem;
		max-width: 26rem;
	}
	/* The sky is behind them. */
	.picks label:not(:hover, :has(:checked)) {
		background: var(--surface);
	}
	.note {
		padding: 0.75rem 1rem;
	}
	ul {
		padding: 0.35rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.85rem;
		min-height: 3.75rem;
		padding: 0.4rem 0.6rem;
		/* A pack has hundreds of them: only what is seen is drawn. */
		content-visibility: auto;
		contain-intrinsic-size: auto 3.75rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.off :global(img) {
		opacity: 0.6;
	}
	/* Quieter by colour, not by fading: faded words are too faint to read. */
	.off .title {
		color: var(--ink-2);
	}
	.name {
		display: grid;
		flex: 1;
		justify-items: start;
		min-width: 0;
		font-size: var(--small);
		overflow-wrap: anywhere;
	}
	.title {
		justify-content: start;
		min-height: 0;
		padding: 0;
		border: 0;
		border-radius: 0.2rem;
		background: none;
		font-size: 1rem;
		text-align: start;
		white-space: normal;
	}
	li > button {
		min-height: 2.35rem;
	}
	.pinned {
		background: var(--accent);
		color: var(--on-accent);
	}
</style>
