<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import Manage from '#lib/components/Manage.svelte';
	import { formatDate } from '#lib/content.ts';

	let { data, children } = $props();
	let o = $derived(data.organization);
	let base = $derived(`/organizations/${o.slug}/settings`);
	// A moderator who is not in it can only dissolve it.
	let parts = $derived(
		data.role
			? [
					{ href: base, label: 'Details', icon: 'settings' as const },
					{ href: `${base}/projects`, label: 'Projects', icon: 'modpack' as const },
					...(data.role === 'owner'
						? [{ href: `${base}/members`, label: 'Members', icon: 'people' as const }]
						: [])
				]
			: []
	);
</script>

<Manage
	back={{ href: '/organizations', label: 'Your organizations' }}
	icon={{ icon: data.icon, type: 'organization' }}
	title={o.name}
	label="Manage organization"
	{parts}
	{children}
>
	{#snippet facts()}
		<p class="muted">Organization since <time datetime={o.created_at}>{formatDate(o.created_at)}</time></p>
	{/snippet}
	{#snippet actions()}
		<a class="button" href="/organizations/{o.slug}"><Icon name="open" />View page</a>
	{/snippet}
</Manage>
