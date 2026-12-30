<script lang="ts">
	import type { components } from '#web/lib/api/schema.d.ts';
	import Field from '#web/lib/components/Field.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import Select from '#web/lib/components/Select.svelte';
	import { api, type Loader } from './api.ts';
	import { act, app, keep, play, reload } from './state.svelte.ts';
	import { fits, what } from './words.ts';
	// In place of web/src/lib/components/Join.svelte: here the game can reach a relay.
	let { server }: { server: components['schemas']['gameServer'] } = $props();

	$effect(() => {
		if (!app.instances) reload().catch((cause) => console.warn(cause));
	});
	let able = $derived(fits(app.instances ?? [], server));
	let picked = $state('');
	let chosen = $derived(able.find((i) => i.id === picked) ?? able[0]);
	let up = $derived(server.status === 'running');
	let on = $derived(!!chosen && chosen.id in app.games);
	let waits = $derived(
		!app.instances || !!app.busy.join || (!!chosen && (!!app.busy[`play ${chosen.id}`] || !!app.job))
	);

	async function join() {
		const to = chosen ?? (await act('join', create));
		if (to) await play(to.id, { server: server.id });
	}
	async function create() {
		const game = server.game_version;
		// Paper and its like are joined with the plain game.
		const loader = (
			['fabric', 'quilt', 'forge', 'neoforge'].includes(server.loader) ? server.loader : 'vanilla'
		) as Loader;
		const made = await api.create({ name: server.name, game, loader, build: null });
		keep(made);
		return made;
	}
</script>

<div class="row panel">
	{#if able.length > 1}
		<Field label="Join with">
			{#snippet control(props)}
				<div class="with" onchange={(e) => (picked = (e.target as HTMLSelectElement).value)}>
					<Select
						name="instance"
						label="Join with"
						value={chosen?.id}
						options={able.map((i) => ({ value: i.id, label: `${i.name} (${what(i)})` }))}
						{...props}
					/>
				</div>
			{/snippet}
		</Field>
	{:else}
		<p class="grow">
			{#if !up}The server has to run before anybody can join.
			{:else if chosen}Joins with your instance {chosen.name}.
			{:else}You have no instance of {server.game_version} yet. Join makes one.{/if}
		</p>
	{/if}
	<button type="button" class="primary" disabled={!up || on || waits} onclick={join}>
		<Icon name="play" filled />{on ? 'Playing' : waits ? 'Please wait' : 'Join'}
	</button>
</div>

<style>
	.panel {
		align-items: end;
		justify-content: space-between;
	}
	.with {
		min-width: 16rem;
	}
	.grow {
		flex: 1;
		align-self: center;
	}
</style>
