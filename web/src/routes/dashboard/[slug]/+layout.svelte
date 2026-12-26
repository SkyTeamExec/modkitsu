<script lang="ts">
	import { page } from '$app/state';
	import Icon from '#lib/components/Icon.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import Tabs from '#lib/components/Tabs.svelte';
	import { atLeast, formatCount, formatDate, TYPES, VISIBILITIES } from '#lib/content.ts';

	let { data, children } = $props();
	let p = $derived(data.project);
	let base = $derived(`/dashboard/${p.slug}`);
	let adding = $derived(`${base}/versions/new`);
	let tabs: [string, string][] = $derived([
		[base, 'Versions'],
		[`${base}/stats`, 'Statistics'],
		...(atLeast(data.role, 'maintainer')
			? ([
					[`${base}/details`, 'Details'],
					[`${base}/tags`, 'Tags'],
					[`${base}/images`, 'Images']
				] as [string, string][])
			: []),
		...(data.role === 'owner' ? ([[`${base}/team`, 'Team']] as [string, string][]) : [])
	]);
</script>

<div class="stack">
	<header>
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
				<a class="button" href="/dashboard"><Icon name="left" />All projects</a>
				<a class="button" href="/projects/{p.slug}"><Icon name="open" />View page</a>
				{#if atLeast(data.role, 'uploader') && p.visibility !== 'hidden' && page.url.pathname !== adding}
					<!-- Making the project public is the next step then. -->
					<a class={['button', !page.data.ready && 'primary']} href={adding}>
						<Icon name="plus" />New version
					</a>
				{/if}
			</div>
		</div>
		<Tabs label="Manage project" {tabs} />
	</header>
	{@render children()}
</div>

<style>
	header {
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.25rem;
		background: var(--panel);
		overflow-wrap: anywhere;
	}
	.head {
		--size: 4rem;
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: center;
		gap: 1rem;
		padding: 1rem;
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
	/* On its own line where not all fit. */
	.actions > .primary {
		flex: 1 0 auto;
	}
	/* The tabs stand on the lower edge of the panel. */
	header > :global(nav ul) {
		padding-inline: 0.25rem;
		border-top: 1px solid var(--line);
		border-bottom: 0;
	}
	@container (min-width: 48rem) {
		.actions > .primary {
			flex: none;
		}
		.head {
			--size: 5.5rem;
			gap: 1.25rem;
			padding: 1.5rem;
		}
		header > :global(nav ul) {
			padding-inline: 0.75rem;
		}
	}
	@container (min-width: 64rem) {
		.head {
			grid-template-columns: auto minmax(0, 1fr) auto;
		}
		.actions {
			grid-column: auto;
		}
	}
</style>
