<script lang="ts">
	import Icon from '#lib/components/Icon.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { atLeast, VISIBILITIES } from '#lib/content.ts';

	let { data, children } = $props();
	let p = $derived(data.project);
	let base = $derived(`/dashboard/${p.slug}`);
	let tabs: [string, string][] = $derived([
		[base, 'Versions'],
		[`${base}/stats`, 'Statistics'],
		...(atLeast(data.role, 'maintainer')
			? ([
					[`${base}/details`, 'Details'],
					[`${base}/images`, 'Images']
				] as [string, string][])
			: []),
		...(data.role === 'owner' ? ([[`${base}/team`, 'Team']] as [string, string][]) : [])
	]);
</script>

<div class="stack">
	<header>
		<ProjectIcon icon={data.icon} type={p.type} />
		<div>
			<h1>{p.title}</h1>
			<p class="row">
				<Badge tone={VISIBILITIES[p.visibility]!.tone}>{VISIBILITIES[p.visibility]!.label}</Badge>
			</p>
		</div>
		<div class="row">
			<a class="button" href="/dashboard"><Icon name="left" />All projects</a>
			<a class="button" href="/projects/{p.slug}"><Icon name="open" />View page</a>
		</div>
	</header>
	<Tabs label="Manage project" {tabs} />
	{@render children()}
</div>

<style>
	header {
		--size: 4.5rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		align-items: center;
		gap: 1rem;
		overflow-wrap: anywhere;
	}
	header div:not(.row) {
		display: grid;
		gap: 0.25rem;
	}
	@media (max-width: 40rem) {
		header .row {
			grid-column: 1 / -1;
		}
	}
</style>
