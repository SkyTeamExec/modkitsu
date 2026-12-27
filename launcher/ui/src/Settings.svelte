<script lang="ts">
	import Avatar from '#web/lib/components/Avatar.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Badge from '#web/lib/components/Badge.svelte';
	import { api, type Settings, type Theme } from './api.ts';
	import { enter, leaveSite, open as show } from './kit/pages.svelte.ts';
	import { act, app, choose, microsoft, offline } from './state.svelte.ts';

	const themes: [Theme, string][] = [
		['system', 'Like the system'],
		['light', 'Light'],
		['dark', 'Dark']
	];
	const save = (change: Partial<Settings>) =>
		act('settings', async () => {
			app.settings = { ...app.settings, ...change };
			await api.setSettings({ settings: $state.snapshot(app.settings) });
		});
	let reading = $state(false);
	let licences = $state('');
	const readLicences = () =>
		act('licences', async () => {
			const answer = await fetch('/licenses.txt');
			if (!answer.ok) throw 'This build of the launcher has no list of licences.';
			licences ||= await answer.text();
			reading = true;
		});
	const open = (url: string) => act('page', () => api.openPage({ url }));

	// Playing offline needs an account here that owns the game, and the name comes from ModKitsu.
	let owned = $derived(!!app.players?.all.some((a) => a.kind === 'microsoft'));
	let chosen = $state<{ name: string; rename_after?: string | null } | null>(null);
	let name = $state('');
	$effect(() => {
		if (!owned || !app.me) return;
		api
			.offlinePlayer()
			.then((player) => {
				chosen = player;
				if (player && !name) name = player.name;
			})
			.catch(() => (chosen = null));
	});
	const takeName = (e: SubmitEvent) => {
		e.preventDefault();
		offline(name).then(() => (chosen = { ...chosen, name }));
	};
</script>

<div class="stack">
	<h1>Settings</h1>
	<section class="panel stack">
		<div>
			<h2>ModKitsu account</h2>
			<p class="muted">Your nickname, skins, library and projects.</p>
		</div>
		{#if app.me}
			<div class="line">
				<span class="who">
					<Avatar name={app.me.username} src={app.me.avatar_url} />
					<strong>{app.me.display_name || app.me.username}</strong>
					<Badge>{app.me.username}</Badge>
				</span>
				<button type="button" onclick={() => show('/settings')}>Edit profile and account</button>
				<button type="button" disabled={app.busy.site} onclick={() => act('site', leaveSite)}>
					Sign out
				</button>
			</div>
		{:else}
			<div>
				<button type="button" disabled={app.busy.site} onclick={enter}>
					{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
				</button>
			</div>
		{/if}
	</section>

	<section class="panel stack">
		<div>
			<h2>Minecraft accounts</h2>
			<p class="muted">
				Microsoft accounts that own Minecraft: Java Edition, only needed to play, and one to play offline
				with. The chosen one plays.
			</p>
		</div>
		{#if app.players?.all.length}
			<ul>
				{#each app.players.all as account (account.uuid)}
					<li>
						<label>
							<input
								type="radio"
								name="account"
								checked={app.players.active === account.uuid}
								onchange={() => choose(account.uuid)}
							/>
							<Avatar name={account.name} /><strong>{account.name}</strong>
							<Badge>{account.kind === 'offline' ? 'Offline' : 'Microsoft'}</Badge>
						</label>
						<button
							type="button"
							onclick={() =>
								act('account', async () => (app.players = await api.forgetAccount({ uuid: account.uuid })))}
							aria-label="Sign out {account.name}"
						>
							Sign out
						</button>
					</li>
				{/each}
			</ul>
		{/if}
		{#if app.players?.ready}
			<div>
				<button
					type="button"
					class={{ primary: !app.players.all.length }}
					disabled={app.busy['sign in']}
					onclick={microsoft}
				>
					{#if app.busy['sign in']}Go on in your browser
					{:else if app.players.all.length}Add another account{:else}Sign in with Microsoft{/if}
				</button>
			</div>
		{:else}
			<p>Signing in is not possible yet: this build of the launcher is not registered with Microsoft.</p>
		{/if}
		<div class="stack">
			<h3>Play offline</h3>
			<p class="muted">
				For playing alone, on a LAN and on servers that do not check accounts. ModKitsu gives out the name, so
				nobody else there plays with it. Another name is another player to your worlds and servers.
			</p>
			{#if !owned}
				<p class="muted">Add a Microsoft account that owns Minecraft: Java Edition first.</p>
			{:else if !app.me}
				<div>
					<button type="button" disabled={app.busy.site} onclick={enter}>
						{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
					</button>
				</div>
			{:else}
				<form class="line" onsubmit={takeName}>
					<label>
						Name
						<input
							bind:value={name}
							required
							minlength="3"
							maxlength="16"
							pattern="[A-Za-z0-9_]+"
							title="3 to 16 letters, digits or underscores"
							autocomplete="off"
							spellcheck="false"
						/>
					</label>
					<button type="submit" disabled={app.busy.offline}>
						{#if !chosen}Add offline account{:else if chosen.name === name}Play offline as {name}{:else}Change
							name{/if}
					</button>
				</form>
				{#if chosen?.rename_after}
					<p class="muted">
						The name can change again from {new Date(chosen.rename_after).toLocaleDateString()}.
					</p>
				{/if}
			{/if}
		</div>
	</section>

	<section class="panel stack">
		<fieldset>
			<legend>Appearance</legend>
			<div class="picks">
				{#each themes as [value, name] (value)}
					<label>
						<input
							type="radio"
							name="theme"
							checked={app.settings.theme === value}
							onchange={() => {
								document.documentElement.dataset.theme = value === 'system' ? '' : value;
								save({ theme: value });
							}}
						/>{name}
					</label>
				{/each}
			</div>
		</fieldset>
		<label class="line">
			<span>
				<strong>Get out of the way</strong>
				<span class="muted">The window goes to the taskbar while you play, and comes back afterwards.</span>
			</span>
			<input
				type="checkbox"
				role="switch"
				checked={app.settings.minimise}
				onchange={(e) => save({ minimise: e.currentTarget.checked })}
			/>
		</label>
	</section>

	<section class="muted about">
		<p>
			ModKitsu Launcher {app.version}. Not an official Minecraft product. Not approved by or associated with
			Mojang or Microsoft. Free software under the GNU AGPL 3.0.
		</p>
		<div class="row">
			<button type="button" onclick={() => open('https://modkitsu.my.id')}>Open ModKitsu</button>
			<button type="button" onclick={() => show('/help')}>Help</button>
			<button type="button" onclick={() => show('/news')}>News</button>
			<button type="button" onclick={() => show('/charts')}>Charts</button>
			<button type="button" onclick={() => show('/changelog')}>Changelog</button>
			<button type="button" onclick={() => show('/legal')}>Legal</button>
			<button type="button" onclick={() => open('https://github.com/SkyTeamExec/modkitsu')}>
				Source code
			</button>
			<button type="button" onclick={readLicences}>Licences of others</button>
		</div>
	</section>
</div>

<Dialog bind:open={reading} title="Licences of others">
	<!-- It scrolls, so the keyboard must reach it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<pre tabindex="0">{licences}</pre>
</Dialog>

<style>
	pre {
		max-height: 60vh;
		overflow: auto;
		font-size: 0.8rem;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	h2,
	legend {
		font-size: 1.125rem;
	}
	legend {
		margin-bottom: 0.75rem;
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li,
	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		min-height: 3rem;
	}
	li label,
	.who {
		display: flex;
		flex: 1;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
		cursor: pointer;
	}
	.who {
		cursor: auto;
	}
	strong {
		font-weight: 500;
	}
	label.line > span {
		display: grid;
	}
	.about {
		display: grid;
		gap: 0.75rem;
		font-size: var(--small);
	}
</style>
