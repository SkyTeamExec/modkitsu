<script lang="ts">
	import Dialog from '#web/lib/components/Dialog.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance } from './api.ts';
	import { act, app, keep } from './state.svelte.ts';
	let { instance, open = $bindable() }: { instance: Instance; open: boolean } = $props();
	let id = $derived(instance.id);
	let points = $state<number[]>();
	$effect(() => {
		if (open) act('points', async () => (points = await api.restorePoints({ id })));
	});
	const back = (at: number) =>
		act(`install ${id}`, async () => {
			keep(await api.restore({ id, at }));
			open = false;
			toast('Mods and settings are as they were');
		});
</script>

<div class="small">
	<Dialog bind:open title="Restore points">
		<div class="stack">
			<p class="muted">
				Kept before mods or the version change: mods, packs and settings of mods. Worlds are not part of it.
			</p>
			{#if points?.length}
				<ul>
					{#each points as at (at)}
						<li>
							<span>{new Date(at).toLocaleString()}</span>
							<button
								type="button"
								disabled={id in app.games || app.busy[`install ${id}`]}
								onclick={() => back(at)}
							>
								Go back to this
							</button>
						</li>
					{/each}
				</ul>
			{:else if points}
				<p>There is none yet. One is made before the next update.</p>
			{/if}
		</div>
	</Dialog>
</div>

<style>
	.small {
		display: contents;
		--dialog: 30rem;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		min-height: 3rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
</style>
