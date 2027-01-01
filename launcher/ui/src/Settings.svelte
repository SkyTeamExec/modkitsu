<script lang="ts">
	import Avatar from '#web/lib/components/Avatar.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Badge from '#web/lib/components/Badge.svelte';
	import { fox } from '#web/lib/fox/home.svelte.ts';
	import Offline from './Offline.svelte';
	import { api, type Settings, type Theme } from './api.ts';
	import { chooseTheme } from '#web/lib/theme.ts';
	import { enter, leaveSite, open as show } from './kit/pages.svelte.ts';
	import { act, app, choose, microsoft, playsOffline } from './state.svelte.ts';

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
				Microsoft accounts that own Minecraft: Java Edition, only needed to play. The chosen one plays.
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
						</label>
						<button
							class="danger"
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
	</section>

	<section class="panel stack">
		<h2>Play offline</h2>
		<Offline
			play={() => choose(null)}
			label={app.players?.active === null && playsOffline() ? 'Used for Play' : 'Use for Play'}
		/>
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
								void chooseTheme(value === 'system' ? '' : value);
								save({ theme: value });
							}}
						/>{name}
					</label>
				{/each}
			</div>
		</fieldset>
		<label class="line">
			<span>
				<strong>Mascot</strong>
				<span class="muted">She walks along the bottom of the window. Click her to say hello.</span>
			</span>
			<input type="checkbox" role="switch" checked={fox.out} onchange={() => fox.toggle()} />
		</label>
		<label class="line">
			<span>
				<strong>Keep running when closed</strong>
				<span class="muted">
					Closing the window leaves the launcher beside the clock. Quit from its icon there.
				</span>
			</span>
			<input
				type="checkbox"
				role="switch"
				checked={app.settings.tray}
				onchange={(e) => save({ tray: e.currentTarget.checked })}
			/>
		</label>
		<label class="line">
			<span>
				<strong>Hide while you play</strong>
				<span class="muted">
					The window goes to that icon when the game starts, and comes back when you leave it.
				</span>
			</span>
			<input
				type="checkbox"
				role="switch"
				checked={app.settings.hide_in_game}
				onchange={(e) => save({ hide_in_game: e.currentTarget.checked })}
			/>
		</label>
		{#if app.discord}
			<label class="line">
				<span>
					<strong>Show what I play on Discord</strong>
					<span class="muted">The name of the instance and its version, while the game is on.</span>
				</span>
				<input
					type="checkbox"
					role="switch"
					checked={app.settings.discord}
					onchange={(e) => save({ discord: e.currentTarget.checked })}
				/>
			</label>
		{/if}
		<label class="line">
			<span>
				<strong>Update by itself</strong>
				<span class="muted">
					A newer launcher is installed when you open this one. Otherwise a button in the sidebar does it.
				</span>
			</span>
			<input
				type="checkbox"
				role="switch"
				checked={app.settings.renew}
				onchange={(e) => save({ renew: e.currentTarget.checked })}
			/>
		</label>
	</section>

	<section class="muted about">
		<p>
			ModKitsu Launcher {app.version}. Not an official Minecraft product. Not approved by or associated with
			Mojang or Microsoft. Free software under the GNU AGPL 3.0.
		</p>
		<div class="row">
			<button type="button" onclick={() => open('https://modkitsu.com')}>Open ModKitsu</button>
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
