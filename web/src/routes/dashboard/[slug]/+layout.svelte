<script lang="ts">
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
			<p><a href="/dashboard">Your projects</a></p>
			<h1>{p.title}</h1>
			<p class="row">
				<Badge tone={VISIBILITIES[p.visibility]!.tone}>{VISIBILITIES[p.visibility]!.label}</Badge>
				<a href="/projects/{p.slug}">View page</a>
			</p>
		</div>
	</header>
	<Tabs label="Manage project" {tabs} />
	{@render children()}
</div>

<style>
	header {
		--size: 4.5rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: center;
		gap: 1rem;
		overflow-wrap: anywhere;
	}
	header div {
		display: grid;
		gap: 0.25rem;
	}
</style>
