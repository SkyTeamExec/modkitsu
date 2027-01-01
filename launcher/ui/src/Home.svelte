<script lang="ts">
	import Drop from '#web/lib/components/Drop.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Loading from '#web/lib/components/Loading.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { formatAgo } from '#web/lib/content.ts';
	import { api, type Instance } from './api.ts';
	import Banner from '#web/lib/components/Banner.svelte';
	import World from '#web/lib/components/story/World.svelte';
	import Create from './Create.svelte';
	import Face from './Face.svelte';
	import JoinWorld from './JoinWorld.svelte';
	import PlayButton from './PlayButton.svelte';
	import UseCode from './UseCode.svelte';
	import { act, app, go, keep, microsoft, playsOffline } from './state.svelte.ts';
	import { aboutLease, what } from './words.ts';

	let creating = $state(false);
	let coding = $state(false);
	let joining = $state(false);
	let edition = $state(localStorage.getItem('edition') === 'bedrock' ? 'bedrock' : 'java');

	// What was played last stands first; what was never played by when it was made.
	let recent = $derived(
		[...(app.instances ?? [])].sort((a, b) => (b.played ?? b.created) - (a.played ?? a.created))
	);
	let last = $derived(recent[0]);
	// Each instance gets an island of its own, the same one every time.
	const island = (id: string) => [...id].reduce((seed, c) => (seed * 31 + c.charCodeAt(0)) | 0, 7);
	const when = (instance: Instance) =>
		instance.id in app.games
			? 'Running'
			: instance.played
				? `Played ${formatAgo(new Date(instance.played * 1000).toISOString())}`
				: 'Not played yet';
	const take = ([file]: File[]) =>
		act('import', async () => {
			const made = await api.dropPack(await file!.arrayBuffer());
			keep(made);
			go({ page: 'instance', id: made.id });
		});
	// Groups by name, then those of none.
	let groups = $derived(
		[...new Set(recent.map((i) => i.group))]
			.sort((a, b) => Number(!a) - Number(!b) || a.localeCompare(b))
			.map((name) => ({ name, members: recent.filter((i) => i.group === name) }))
	);
	const move = () =>
		act('import', async () => {
			const made = await api.bring();
			if (!made) return;
			keep(made);
			go({ page: 'instance', id: made.id });
		});
	const bring = () =>
		act('import', async () => {
			const made = await api.import();
			if (!made) return;
			keep(made);
			go({ page: 'instance', id: made.id });
		});
</script>

{#snippet ways()}
	<div class="row">
		<button type="button" class={{ primary: !app.instances?.length }} onclick={() => (creating = true)}>
			<Icon name="plus" />New instance
		</button>
		<button type="button" onclick={() => go({ page: 'discover', kind: 'modpack' })}>Browse modpacks</button>
		<button type="button" disabled={app.busy.import} title="You can also drop it here" onclick={bring}>
			Import a file
		</button>
		<button
			type="button"
			disabled={app.busy.import}
			title="Choose the folder of an instance of Prism Launcher, MultiMC, CurseForge or GDLauncher"
			onclick={move}
		>
			From another launcher
		</button>
		<button type="button" onclick={() => (coding = true)}>Use a code</button>
		<button type="button" onclick={() => (joining = true)}>Join a friend</button>
	</div>
{/snippet}

<Drop
	title="Drop to make an instance"
	about="A modpack of ModKitsu or Modrinth, as .mrpack or .zip"
	ends={['.mrpack', '.zip']}
	closed={app.busy.import ? 'A modpack is already being installed' : undefined}
	{take}
/>
<div class="stack">
	<div class="picks" role="group" aria-label="Edition">
		{#each [['java', 'Java Edition'], ['bedrock', 'Bedrock Edition']] as const as [value, name] (value)}
			<label>
				<input
					type="radio"
					name="edition"
					checked={edition === value}
					onchange={() => {
						edition = value;
						localStorage.setItem('edition', value);
					}}
				/>{name}
			</label>
		{/each}
	</div>
	{#if edition === 'bedrock'}
		<h1>Bedrock Edition</h1>
		<section class="panel stack">
			{#if app.os === 'windows'}
				<p>
					ModKitsu opens Minecraft for Windows for you. You need the Microsoft account that owns it; you sign
					in there, not here.
				</p>
				<div>
					<button
						type="button"
						class="primary"
						disabled={app.busy.bedrock}
						onclick={() => act('bedrock', () => api.openBedrock())}
					>
						<Icon name="play" />Play Bedrock
					</button>
				</div>
			{:else}
				<p>Bedrock Edition does not run on this system. On a computer it needs Windows.</p>
			{/if}
			<p class="muted">Instances, mods and the skins you wear here are for Java Edition.</p>
		</section>
	{:else}
		{#if app.players && !app.players.all.length}
			<section class="panel row sign">
				<div>
					<h2>To play, add your Minecraft</h2>
					<p class="muted">
						Only the button Play needs the Microsoft account that owns Minecraft: Java Edition. Everything
						else works without it.
					</p>
				</div>
				{#if app.players.ready}
					<button type="button" class="primary" disabled={app.busy['sign in']} onclick={microsoft}>
						{app.busy['sign in'] ? 'Go on in your browser' : 'Sign in with Microsoft'}
					</button>
				{:else}
					<p class="muted">Not possible yet: this build is not registered with Microsoft.</p>
				{/if}
			</section>
		{/if}
		{#if app.players?.active === null && playsOffline()}
			<p class="muted">
				You play offline as {app.lease?.handle}: singleplayer, a LAN and servers with
				<code>online-mode=false</code>. {aboutLease(app.lease).words}
			</p>
		{/if}
		{#if last}
			<section class="hero" aria-label="Jump back in">
				<div class="land"><World seed={island(last.id)} /></div>
				<div class="bar">
					<Face src={last.picture || last.icon} size="big" own />
					<div>
						<h1>{last.name}</h1>
						<p class="muted">{what(last)}. {when(last)}.</p>
					</div>
					<div class="row">
						<button type="button" onclick={() => go({ page: 'instance', id: last.id })}>
							<Icon name="settings" />Manage
						</button>
						<PlayButton instance={last} />
					</div>
				</div>
			</section>
			<header class="row">
				<h2>Your instances</h2>
				{@render ways()}
			</header>
			{#each groups as { name, members } (name)}
				{#if groups.length > 1 || name}<h3>{name || 'Without a group'}</h3>{/if}
				<ul>
					{#each members as instance (instance.id)}
						<li>
							<button type="button" class="open" onclick={() => go({ page: 'instance', id: instance.id })}>
								<span class="land"><Banner seed={instance.id} /></span>
								<Face src={instance.picture || instance.icon} size="large" own />
								<strong>{instance.name}</strong>
								<span class="muted">{what(instance)}</span>
							</button>
							<div class="line">
								<span class="muted">{when(instance)}</span>
								<PlayButton {instance} />
							</div>
						</li>
					{/each}
					{#if name === groups.at(-1)?.name}
						<li class="new">
							<button type="button" onclick={() => (creating = true)}>
								<Icon name="plus" /><strong>New instance</strong>
								<span class="muted">Its own version, mods and worlds</span>
							</button>
						</li>
					{/if}
				</ul>
			{/each}
		{:else if app.instances}
			<h1>Your instances</h1>
			<EmptyState title="No instance yet">
				<p>
					An instance is one Minecraft with its own version, mods and worlds. You can have as many as you
					like.
				</p>
				{@render ways()}
			</EmptyState>
		{:else if !app.problem}<Loading />{/if}
	{/if}
</div>

{#if creating}<Create bind:open={creating} />{/if}
{#if coding}<UseCode bind:open={coding} />{/if}
{#if joining}<JoinWorld bind:open={joining} />{/if}

<style>
	/* The sky is behind them. */
	.picks label:not(:hover, :has(:checked)) {
		background: var(--surface);
	}
	header,
	.sign {
		justify-content: space-between;
		gap: 0.75rem 1.5rem;
	}
	header {
		margin-top: 0.75rem;
	}
	.hero,
	li:not(.new) {
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
	}
	.hero .land {
		position: relative;
		isolation: isolate;
		height: clamp(12rem, 36vh, 22rem);
		background: var(--air);
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1rem;
		padding: 0 1.1rem 1rem;
	}
	/* Its picture stands half on the landscape. */
	.bar > :global(:first-child) {
		position: relative;
		margin-top: -1.75rem;
		box-shadow: 0 0 0 3px var(--panel);
	}
	.bar > div:nth-child(2) {
		flex: 1;
		min-width: 12rem;
		padding-top: 0.75rem;
		overflow-wrap: anywhere;
	}
	.bar > .row {
		padding-top: 0.75rem;
	}
	h1 {
		font-size: 1.6rem;
		line-height: 1.2;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
		gap: 0.9rem;
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		grid-template-rows: 1fr auto;
	}
	.open {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		justify-items: start;
		align-content: start;
		gap: 0.15rem;
		width: 100%;
		min-width: 0;
		padding: 0 0 0.6rem;
		border: 0;
		border-radius: 0;
		background: none;
		text-align: start;
		white-space: normal;
		overflow-wrap: anywhere;
	}
	.open:hover {
		background: var(--hover);
	}
	.open:focus-visible {
		outline-offset: -3px;
	}
	.open .land {
		width: 100%;
		height: 6rem;
	}
	.open > :global(:nth-child(2)) {
		position: relative;
		margin: -2rem 0 0.35rem 0.85rem;
		box-shadow: 0 0 0 3px var(--panel);
	}
	.open > strong,
	.open > .muted {
		padding-inline: 0.85rem;
		font-weight: 400;
	}
	strong {
		font-size: 1.1rem;
		line-height: 1.3;
	}
	.open > strong {
		font-weight: 600;
	}
	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
		padding: 0.5rem 0.75rem 0.75rem 0.85rem;
		font-size: var(--small);
	}
	.line :global(button) {
		min-height: 2.35rem;
		font-size: 1rem;
	}
	.new button {
		display: grid;
		place-content: center;
		justify-items: center;
		gap: 0.25rem;
		width: 100%;
		height: 100%;
		min-height: 12rem;
		border: 2px dashed var(--line);
		border-radius: var(--radius-lg);
		background: var(--surface);
		white-space: normal;
	}
	.new button:hover {
		border-color: var(--accent);
	}
	.new span {
		font-weight: 400;
		font-size: var(--small);
	}
	h2,
	h3 {
		font-size: 1.25rem;
	}
</style>
