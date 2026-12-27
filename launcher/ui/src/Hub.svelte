<script lang="ts">
	import Avatar from '#web/lib/components/Avatar.svelte';
	import Icon, { type IconName } from '#web/lib/components/Icon.svelte';
	import { formatDate } from '#web/lib/content.ts';
	import { app, enter, openSite } from './state.svelte.ts';

	type Place = [path: string, name: string, about: string, icon: IconName];
	const yours: Place[] = [
		['/library', 'Library', 'Projects you follow', 'library'],
		['/library/collections', 'Collections', 'Lists you made of projects', 'bookmark'],
		['/notifications', 'Inbox', 'News about what you follow', 'inbox'],
		['/dashboard', 'Your projects', 'Versions, team and numbers', 'dashboard'],
		['/dashboard/new', 'New project', 'Share what you made', 'plus'],
		['/settings', 'Account', 'Profile, sign-in and safety', 'settings']
	];
	const everybody: Place[] = [
		['/search', 'All projects', 'Plugins and data packs too', 'search'],
		['/charts', 'Charts', 'What people download now', 'charts'],
		['/collections', 'Collections', 'Lists others made', 'bookmark'],
		['/creators', 'For creators', 'Publish and earn', 'revenue'],
		['/news', 'News', 'What happens at ModKitsu', 'globe'],
		['/help', 'Help', 'Answers and rules', 'help']
	];
</script>

{#snippet places(list: Place[])}
	<ul>
		{#each list as [path, name, about, icon] (path)}
			<li>
				<button type="button" onclick={() => openSite(path)}>
					<Icon name={icon} /><span><strong>{name}</strong><small>{about}</small></span>
				</button>
			</li>
		{/each}
	</ul>
{/snippet}

<div class="stack">
	<h1>ModKitsu</h1>
	{#if app.me}
		{const me = $derived(app.me)}
		<section class="panel row">
			<span class="who">
				<Avatar name={me.username} src={me.avatar_url} />
				<span>
					<strong>{me.username}</strong>
					<small>
						{#if me.rename_after}You can change your nickname again on {formatDate(me.rename_after)}.
						{:else}Your nickname. Nobody else can have it, and you can change it once a week.{/if}
					</small>
				</span>
			</span>
			<span class="row">
				<button type="button" onclick={() => openSite(`/users/${me.username}`)}>
					<Icon name="person" />Profile
				</button>
				<button type="button" disabled={!!me.rename_after} onclick={() => openSite('/settings')}>
					<Icon name="edit" />Change nickname
				</button>
			</span>
		</section>
		<section class="stack">
			<h2>Yours</h2>
			{@render places(yours)}
		</section>
	{:else if app.me === null}
		<section class="panel row">
			<div>
				<h2>Your ModKitsu account</h2>
				<p class="muted">
					Gives you a nickname nobody else can have, and keeps your skins, library and projects.
				</p>
			</div>
			<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
				{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
			</button>
		</section>
	{/if}
	<section class="stack">
		<h2>Explore</h2>
		{@render places(everybody)}
	</section>
</div>

<style>
	.panel {
		justify-content: space-between;
		gap: 1rem 1.5rem;
	}
	.who {
		display: flex;
		align-items: center;
		gap: 0.9rem;
		font-size: 1.125rem;
	}
	.who > span:last-child,
	li span {
		display: grid;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	h2 {
		font-size: 1.125rem;
	}
	.stack > .stack {
		gap: 0.6rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	li button {
		justify-content: start;
		gap: 0.9rem;
		width: 100%;
		height: 100%;
		padding: 0.9rem 1rem;
		border-color: var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		text-align: start;
		white-space: normal;
	}
	li button:hover {
		background: var(--hover);
	}
	li button > :global(svg) {
		flex: none;
		width: 1.4rem;
		height: 1.4rem;
		color: var(--ink-2);
	}
	strong {
		font-weight: 600;
	}
	small {
		color: var(--ink-2);
		font-size: var(--small);
		font-weight: 400;
	}
</style>
