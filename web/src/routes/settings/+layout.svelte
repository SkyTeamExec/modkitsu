<script lang="ts">
	import Avatar from '#lib/components/Avatar.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import SideNav from '#lib/components/SideNav.svelte';

	let { data, children } = $props();
	let name = $derived(data.account.display_name || data.account.username);
</script>

<div class="stack">
	<header>
		<Avatar {name} src={data.account.avatar_url} />
		<div>
			<h1>Settings</h1>
			<p class="muted">{name}</p>
		</div>
		<a class="button" href="/users/{data.account.username}"><Icon name="open" />See your profile</a>
	</header>
	<SideNav
		label="Settings"
		parts={[
			{ href: '/settings', label: 'Account', icon: 'person' },
			{ href: '/settings/skins', label: 'Skins', icon: 'edit' },
			{ href: '/settings/accounts', label: 'Linked accounts', icon: 'link' },
			{ href: '/settings/plan', label: 'Plan', icon: 'server' },
			{ href: '/settings/security', label: 'Security', icon: 'moderation' },
			{ href: '/settings/notifications', label: 'Notifications', icon: 'inbox' },
			{ href: '/settings/tokens', label: 'API tokens', icon: 'code' }
		]}
	/>
	{@render children()}
</div>

<style>
	header {
		--face: 4rem;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem 1.25rem;
		overflow-wrap: anywhere;
	}
	header div {
		flex: 1;
		min-width: 10rem;
	}
	/* What it is about on the left, the controls on the right. */
	:global(.setting) {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1.25rem 3rem;
	}
	:global(.setting > .about) {
		display: grid;
		gap: 0.6rem;
	}
	:global(.setting > .about p) {
		color: var(--ink-2);
	}
	@container (min-width: 50rem) {
		:global(.setting) {
			grid-template-columns: 17rem minmax(0, 1fr);
		}
	}
</style>
