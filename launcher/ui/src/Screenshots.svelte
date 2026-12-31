<script lang="ts">
	import { onDestroy } from 'svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance, type Screenshot } from './api.ts';
	import { act, app } from './state.svelte.ts';
	let { instance }: { instance: Instance } = $props();
	let id = $derived(instance.id);
	type Shot = Screenshot & { url: string };
	let shots = $state<Shot[]>();
	let shown = $state<Shot>();
	/** How many are read; a folder can hold thousands. */
	let most = $state(24);
	let all = $state(0);
	const read = new Map<string, string>();
	onDestroy(() => read.forEach((url) => URL.revokeObjectURL(url)));

	// Again when a game ends.
	$effect(() => {
		void (id in app.games);
		const upTo = most;
		act(`screenshots ${id}`, async () => {
			const found = await api.screenshots({ id });
			all = found.length;
			const next: Shot[] = [];
			for (const one of found.slice(0, upTo)) {
				let url = read.get(one.name);
				if (!url) {
					url = URL.createObjectURL(
						new Blob([await api.screenshot({ id, name: one.name })], { type: 'image/png' })
					);
					read.set(one.name, url);
				}
				next.push({ ...one, url });
			}
			shots = next;
		});
	});
	const when = (shot: Screenshot) => new Date(shot.taken * 1000).toLocaleString();
	const remove = (shot: Shot) =>
		act('screenshot', async () => {
			await api.removeScreenshot({ id, name: shot.name });
			shown = undefined;
			shots = shots?.filter((s) => s.name !== shot.name);
			all--;
			toast('Screenshot deleted');
		});
</script>

{#if shots?.length}
	<div class="row">
		<button type="button" onclick={() => act('folder', () => api.openFolder({ id, folder: 'screenshots' }))}>
			<Icon name="folder" />Folder
		</button>
	</div>
	<ul>
		{#each shots as shot (shot.name)}
			<li>
				<button type="button" onclick={() => (shown = shot)}>
					<img src={shot.url} alt="Taken {when(shot)}" />
					<span class="muted">{when(shot)}</span>
				</button>
			</li>
		{/each}
	</ul>
	{#if all > shots.length}<button type="button" onclick={() => (most += 24)}>Show more</button>{/if}
{:else if shots}
	<EmptyState title="No screenshots yet"><p>Press F2 in the game to take one.</p></EmptyState>
{/if}

<div class="wide">
	<Dialog
		bind:open={() => !!shown, (open) => open || (shown = undefined)}
		title={shown ? when(shown) : 'Screenshot'}
	>
		{#if shown}
			{const one = $derived(shown)}
			<div class="stack">
				<img src={one.url} alt={one.name} />
				<div class="answers">
					<button type="button" class="destroy" disabled={app.busy.screenshot} onclick={() => remove(one)}>
						Delete
					</button>
					<button type="button" class="primary" onclick={() => (shown = undefined)}>Close</button>
				</div>
			</div>
		{/if}
	</Dialog>
</div>

<style>
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(14rem, 1fr));
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li button {
		display: grid;
		width: 100%;
		gap: 0.35rem;
		padding: 0.4rem;
		border-radius: var(--radius-lg);
		white-space: normal;
	}
	img {
		width: 100%;
		border-radius: var(--radius);
		object-fit: cover;
	}
	li img {
		aspect-ratio: 16 / 9;
	}
	.wide {
		display: contents;
		--dialog: 60rem;
	}
</style>
