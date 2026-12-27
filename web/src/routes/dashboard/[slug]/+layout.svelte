<script lang="ts">
	import { page } from '$app/state';
	import Icon from '#lib/components/Icon.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Manage from '#lib/components/Manage.svelte';
	import { atLeast, formatCount, formatDate, TYPES, VISIBILITIES } from '#lib/content.ts';

	let { data, children } = $props();
	let p = $derived(data.project);
	let base = $derived(`/dashboard/${p.slug}`);
	let adding = $derived(`${base}/versions/new`);
	// In the order somebody fills a new project; what is only looked at comes last.
	let parts = $derived([
		...(atLeast(data.role, 'maintainer')
			? [
					{ href: base, label: 'Details', icon: 'settings' as const },
					{ href: `${base}/tags`, label: 'Tags', icon: 'tag' as const },
					{ href: `${base}/images`, label: 'Images', icon: 'resourcepack' as const }
				]
			: []),
		{
			...{ href: `${base}/versions`, label: 'Versions', icon: 'modpack' as const },
			under: `${base}/versions`
		},
		...(data.role === 'owner' ? [{ href: `${base}/team`, label: 'Team', icon: 'people' as const }] : []),
		{ href: `${base}/stats`, label: 'Statistics', icon: 'charts' as const }
	]);
</script>

<Manage
	back={{ href: '/dashboard', label: 'All projects' }}
	icon={{ icon: data.icon, type: p.type }}
	title={p.title}
	label="Manage project"
	{parts}
	{children}
>
	{#snippet facts()}
		<dl>
			<div>
				<dt class="visually-hidden">Visibility</dt>
				<dd>
					<Badge tone={VISIBILITIES[p.visibility]!.tone}>{VISIBILITIES[p.visibility]!.label}</Badge>
				</dd>
			</div>
			<div>
				<dt class="visually-hidden">Type</dt>
				<dd><Icon name={p.type} />{TYPES[p.type].one}</dd>
			</div>
			<div>
				<dt class="visually-hidden">Downloads</dt>
				<dd><Icon name="download" />{formatCount(p.downloads)}</dd>
			</div>
			<div>
				<dt class="visually-hidden">Updated</dt>
				<dd>
					<Icon name="calendar" /><time datetime={p.updated_at}>{formatDate(p.updated_at)}</time>
				</dd>
			</div>
		</dl>
	{/snippet}
	{#snippet actions()}
		<a class="button" href="/projects/{p.slug}"><Icon name="open" />View page</a>
		{#if atLeast(data.role, 'uploader') && p.visibility !== 'hidden' && page.url.pathname !== adding}
			<!-- Making the project public is the next step then. -->
			<a class={['button', !page.data.ready && 'primary']} href={adding}>
				<Icon name="plus" />New version
			</a>
		{/if}
	{/snippet}
</Manage>

<style>
	dl {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.3rem 1.1rem;
	}
	dd {
		display: flex;
		align-items: center;
		gap: 0.4rem;
	}
</style>
