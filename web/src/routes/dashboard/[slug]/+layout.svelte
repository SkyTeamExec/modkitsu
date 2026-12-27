<script lang="ts">
	import { page } from '$app/state';
	import Icon from '#lib/components/Icon.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import SideNav from '#lib/components/SideNav.svelte';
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

<div class="manage">
	<header>
		<a class="button quiet" href="/dashboard"><Icon name="left" />All projects</a>
		<div class="head">
			<ProjectIcon icon={data.icon} type={p.type} />
			<div class="what">
				<h1>{p.title}</h1>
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
			</div>
			<div class="row actions">
				<a class="button" href="/projects/{p.slug}"><Icon name="open" />View page</a>
				{#if atLeast(data.role, 'uploader') && p.visibility !== 'hidden' && page.url.pathname !== adding}
					<!-- Making the project public is the next step then. -->
					<a class={['button', !page.data.ready && 'primary']} href={adding}>
						<Icon name="plus" />New version
					</a>
				{/if}
			</div>
		</div>
	</header>
	<SideNav label="Manage project" {parts} tall />
	<div class="work"><div class="stack">{@render children()}</div></div>
</div>

<style>
	.manage {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		align-items: start;
		gap: 1.5rem;
	}
	header {
		display: grid;
		gap: 0.75rem;
		overflow-wrap: anywhere;
	}
	header > .button {
		justify-self: start;
		margin-inline-start: -0.7rem;
	}
	.head {
		--size: 4rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: center;
		gap: 1rem;
	}
	.head > :global(.project-icon) {
		view-transition-name: project-icon;
		border-radius: 0.9rem;
	}
	.what {
		display: grid;
		gap: 0.4rem;
	}
	h1 {
		font-size: clamp(1.5rem, 4cqw, 2.25rem);
	}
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
	.actions {
		grid-column: 1 / -1;
	}
	.actions > .button {
		flex: 1 0 auto;
	}
	/* What stands in it measures the room beside the navigation, not the whole page. */
	.work {
		container-type: inline-size;
		min-width: 0;
	}
	@container (min-width: 50rem) {
		.manage {
			grid-template-columns: 12.5rem minmax(0, 1fr);
		}
		header {
			grid-column: 1 / -1;
		}
		.head {
			--size: 5rem;
			grid-template-columns: auto minmax(0, 1fr) auto;
			gap: 1.25rem;
		}
		.actions {
			grid-column: auto;
		}
	}
</style>
