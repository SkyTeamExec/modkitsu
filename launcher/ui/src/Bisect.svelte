<script lang="ts">
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Bisect, type Instance } from './api.ts';
	import PlayButton from './PlayButton.svelte';
	import { act, app, keep } from './state.svelte.ts';
	// A search that halves the mods in turns: the person plays and says whether it still breaks.
	let { instance, search = $bindable() }: { instance: Instance; search: Bisect | null } = $props();
	let id = $derived(instance.id);
	let on = $derived(id in app.games);
	const title = (file: string) => instance.items.find((i) => i.file === file)?.title ?? file;
	const answer = (breaks: boolean) =>
		act('bisect', async () => {
			search = await api.bisectAnswer({ id, breaks });
			keep(await api.instance({ id }));
		});
	const stop = () =>
		act('bisect', async () => {
			await api.bisectStop({ id });
			search = null;
			keep(await api.instance({ id }));
			toast('All mods are on as before');
		});
	const off = () =>
		act('bisect', async () => {
			keep(await api.switch({ id, kind: 'mod', file: search!.found!, on: false }));
			search = null;
		});
</script>

{#if search}
	<section class="panel stack" aria-label="Looking for the mod that breaks the game" role="status">
		{#if search.found}
			<div>
				<h2>It is {title(search.found)}</h2>
				<p class="muted">All mods are on again, as before. Update it, or switch it off.</p>
			</div>
			<div class="row">
				<button type="button" class="primary" disabled={app.busy.bisect || on} onclick={off}>
					Switch it off
				</button>
				<button type="button" onclick={() => (search = null)}>Keep it on</button>
			</div>
		{:else}
			<div>
				<h2>Looking for the mod that breaks the game</h2>
				<p class="muted">
					{search.suspects.length} mods can still be it. Some of them are switched off for this try: play, close
					the game, and say what happened.
				</p>
			</div>
			<div class="row">
				<PlayButton {instance} />
				<button type="button" disabled={app.busy.bisect || on} onclick={() => answer(true)}>
					It still breaks
				</button>
				<button type="button" disabled={app.busy.bisect || on} onclick={() => answer(false)}>
					It works now
				</button>
				<button type="button" class="quiet" disabled={app.busy.bisect || on} onclick={stop}>
					Stop looking
				</button>
			</div>
		{/if}
	</section>
{/if}

<style>
	h2 {
		font-size: 1.125rem;
	}
</style>
