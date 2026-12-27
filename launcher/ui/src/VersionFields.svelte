<script lang="ts">
	import Field from '#web/lib/components/Field.svelte';
	import Select from '#web/lib/components/Select.svelte';
	import { api, type Build, type Loader, type Versions } from './api.ts';
	import { KINDS, LOADERS, ofKind } from './words.ts';
	// Which Minecraft, with which mod loader. `ready` once there is such a thing.
	type Props = { game: string; loader: Loader; build: string | null; ready: boolean };
	let {
		game = $bindable(),
		loader = $bindable(),
		build = $bindable(),
		ready = $bindable(false)
	}: Props = $props();

	let list = $state<Versions>();
	let kind = $state('release');
	let builds = $state<Build[]>();
	let problem = $state('');
	let tries = $state(0);

	$effect(() => {
		void tries;
		problem = '';
		api.versions().then(
			(all) => {
				list = all;
				game ||= all.latest.release;
				kind = all.versions.find((v) => v.id === game)?.kind ?? 'release';
			},
			(cause) => (problem = `The versions could not be loaded. ${cause}`)
		);
	});
	$effect(() => {
		void tries;
		builds = undefined;
		if (!game || loader === 'vanilla') return;
		problem = '';
		const asked = [game, loader].join();
		api.builds({ game, loader }).then(
			(all) => {
				if (asked === [game, loader].join()) builds = all;
			},
			(cause) => (problem = `The builds of ${LOADERS[loader]} could not be loaded. ${cause}`)
		);
	});
	let none = $derived(loader !== 'vanilla' && builds?.length === 0);
	$effect(() => {
		ready = !!game && (loader === 'vanilla' || !!builds?.length);
	});

	let shown = $derived(list ? ofKind(list.versions, kind) : []);
	function pickKind(next: string) {
		kind = next;
		game = (list && ofKind(list.versions, next)[0]?.id) ?? game;
		build = null;
	}
</script>

<fieldset>
	<legend>Mod loader</legend>
	<div class="picks">
		{#each Object.entries(LOADERS) as [value, name] (value)}
			<label>
				<input
					type="radio"
					name="loader"
					checked={loader === value}
					onchange={() => {
						loader = value as Loader;
						build = null;
					}}
				/>{name}
			</label>
		{/each}
	</div>
</fieldset>
<fieldset>
	<legend>Version of Minecraft</legend>
	<div class="version">
		<div class="picks">
			{#each KINDS as [value, name] (value)}
				<label>
					<input type="radio" name="kind" checked={kind === value} onchange={() => pickKind(value)} />{name}
				</label>
			{/each}
		</div>
		{#if list}
			{#key shown}
				<div onchange={(e) => ((game = (e.target as HTMLSelectElement).value), (build = null))}>
					<Select
						name="game"
						label="Version of Minecraft"
						value={game}
						options={shown.map(({ id }) => ({
							value: id,
							label: id === list?.latest.release ? `${id} (latest)` : id
						}))}
					/>
				</div>
			{/key}
		{/if}
	</div>
</fieldset>
{#if loader !== 'vanilla' && builds?.length}
	{#key builds}
		<div onchange={(e) => (build = (e.target as HTMLSelectElement).value || null)}>
			<Field label="Build of {LOADERS[loader]}" hint="The newest stable one is right for almost everybody.">
				{#snippet control(own)}
					<Select
						name="build"
						label="Build of {LOADERS[loader]}"
						value={build ?? ''}
						options={[
							{ value: '', label: 'Newest stable' },
							...(builds ?? []).map((b) => ({
								value: b.version,
								label: b.stable ? b.version : `${b.version} (testing)`
							}))
						]}
						{...own}
					/>
				{/snippet}
			</Field>
		</div>
	{/key}
{/if}
{#if loader === 'forge'}
	<p class="muted small">
		Forge is paid for by the ads on its site. If you like it, <button
			type="button"
			class="link"
			onclick={() => api.openPage({ url: 'https://files.minecraftforge.net/' })}
		>
			visit them
		</button>.
	</p>
{/if}
<p role="status" class="small">
	{#if none}{LOADERS[loader]} has no build for {game}. Choose another version or loader.
	{:else if !problem && loader !== 'vanilla' && !builds}Looking for {LOADERS[loader]}…{/if}
</p>
{#if problem}
	<div class="row" role="alert">
		<p class="error">{problem}</p>
		<button type="button" onclick={() => tries++}>Try again</button>
	</div>
{/if}

<style>
	legend {
		margin-bottom: 0.4rem;
	}
	.version {
		display: grid;
		gap: 0.6rem;
	}
	.small {
		font-size: var(--small);
	}
	.small:empty {
		display: none;
	}
	.link {
		display: inline;
		min-height: 0;
		padding: 0;
		border: 0;
		border-radius: 0;
		background: none;
		color: var(--link);
		text-decoration: underline;
		text-underline-offset: 0.15em;
	}
</style>
