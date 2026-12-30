<script lang="ts">
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { formatAgo } from '#web/lib/content.ts';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance, type World } from './api.ts';
	import { act, app, play } from './state.svelte.ts';
	let { instance }: { instance: Instance } = $props();
	let id = $derived(instance.id);
	let worlds = $state<World[]>();
	let on = $derived(id in app.games);
	// Older ones cannot be told which world to open.
	let quick = $derived(/^(1\.(2\d)|2\d\.)/.test(instance.game));
	$effect(() => {
		void on;
		act(`worlds ${id}`, async () => (worlds = await api.worlds({ id })));
	});
	const copy = () =>
		act('copy', async () => {
			await api.backUp({ id });
			toast('Worlds copied');
		});
</script>

{#if worlds?.length}
	<div class="row">
		<button type="button" disabled={app.busy.copy || on} onclick={copy}>
			<Icon name="copy" />Make a copy of all worlds
		</button>
		<button type="button" onclick={() => act('folder', () => api.openFolder({ id, folder: 'backups' }))}>
			<Icon name="folder" />Copies
		</button>
		<button type="button" onclick={() => act('folder', () => api.openFolder({ id, folder: 'saves' }))}>
			<Icon name="folder" />Worlds
		</button>
	</div>
	<ul>
		{#each worlds as { folder, played } (folder)}
			<li>
				<div>
					<strong>{folder}</strong>
					<span class="muted">Played {formatAgo(new Date(played * 1000).toISOString())}</span>
				</div>
				{#if quick}
					<button
						type="button"
						disabled={on || !!app.busy[`play ${id}`]}
						onclick={() => play(id, { world: folder })}
					>
						<Icon name="play" filled />Play this world
					</button>
				{/if}
			</li>
		{/each}
	</ul>
	<p class="muted">
		Before an instance moves to another version of Minecraft, its worlds are copied by themselves.
	</p>
{:else if worlds}
	<EmptyState title="No worlds yet"><p>The worlds you make in the game are listed here.</p></EmptyState>
{/if}

<style>
	ul {
		padding: 0.35rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem 1rem;
		padding: 0.6rem 0.75rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li > div {
		display: grid;
		min-width: 0;
		font-size: var(--small);
		overflow-wrap: anywhere;
	}
	strong {
		font-size: 1rem;
		font-weight: 500;
	}
</style>
