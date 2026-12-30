<script lang="ts">
	import Badge from '#web/lib/components/Badge.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { menu } from '#web/lib/popup.ts';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Source } from './api.ts';
	import Confirm from './Confirm.svelte';
	import Content from './Content.svelte';
	import Export from './Export.svelte';
	import Face from './Face.svelte';
	import Logs from './Logs.svelte';
	import Options from './Options.svelte';
	import PlayButton from './PlayButton.svelte';
	import { act, app, back, go, instanceOf, keep, reload } from './state.svelte.ts';
	import Tabs from './Tabs.svelte';
	import { duration, SITES, what } from './words.ts';
	import Worlds from './Worlds.svelte';
	let { id }: { id: string } = $props();

	let instance = $derived(instanceOf(id));
	let tab = $state<'content' | 'worlds' | 'logs' | 'options'>('content');
	let deleting = $state(false);
	let exporting = $state(false);

	// Files come and go without the launcher.
	$effect(() => {
		act(`look ${id}`, async () => keep(await api.instance({ id })));
	});
	const repair = () =>
		act(`install ${id}`, async () => {
			keep(await api.install({ id, repair: true }));
			toast('Everything is in its place');
		});
	const remove = () =>
		act(`delete ${id}`, async () => {
			await api.delete({ id });
			await reload();
			go({ page: 'home' });
			toast('Instance deleted');
		});
	const openPack = (pack: { source: Source; project: string }) =>
		go({ page: 'project', source: pack.source, id: pack.project });
</script>

{#if instance}
	<div class="stack">
		{#if app.views.length > 1}
			<div>
				<button type="button" class="quiet" onclick={back}><Icon name="back" />Back</button>
			</div>
		{/if}
		<header>
			<button
				type="button"
				class="quiet picture"
				aria-label="Change the picture"
				onclick={() => (tab = 'options')}
			>
				<Face src={instance.picture || instance.icon} size="big" own />
				<span><Icon name="edit" /></span>
			</button>
			<div class="about">
				<h1>{instance.name}</h1>
				<p class="muted">
					{what(instance)}{#if instance.played_seconds >= 60}, played for {duration(
							instance.played_seconds
						)}{/if}
				</p>
				{#if !instance.installed && app.job?.instance !== id}<Badge tone="warn">
						Not complete, Play gets the rest
					</Badge>{/if}
			</div>
			<div class="row">
				<PlayButton {instance} />
				<button type="button" onclick={() => act('folder', () => api.openFolder({ id, folder: '' }))}>
					<Icon name="folder" />Folder
				</button>
				<button type="button" class="quiet" aria-label="More" popovertarget="instance-more">
					<Icon name="more" />
				</button>
				<div id="instance-more" class="pop menu" popover="auto" ontoggle={menu}>
					<button type="button" popovertarget="instance-more" onclick={repair}>
						<Icon name="check" />Check and repair files
					</button>
					<button type="button" popovertarget="instance-more" onclick={() => (exporting = true)}>
						<Icon name="upload" />Export as modpack
					</button>
					{#if instance.pack}
						{const pack = $derived(instance.pack)}
						<button type="button" popovertarget="instance-more" onclick={() => openPack(pack)}>
							<Icon name="modpack" />Its modpack on {SITES[pack.source]}
						</button>
					{/if}
					<button type="button" popovertarget="instance-more" onclick={() => (deleting = true)}>
						<Icon name="trash" />Delete
					</button>
				</div>
			</div>
		</header>
		<Tabs
			label="Parts of this instance"
			bind:at={tab}
			tabs={[
				['content', 'Content', instance.items.length],
				['worlds', 'Worlds'],
				['logs', 'Logs'],
				['options', 'Options']
			]}
		/>
		{#if tab === 'content'}<Content {instance} />
		{:else if tab === 'worlds'}<Worlds {instance} />
		{:else if tab === 'logs'}<Logs {instance} />
		{:else}<Options {instance} />{/if}
	</div>
	<Confirm bind:open={deleting} title="Delete {instance.name}?" yes="Delete for good" destroy onyes={remove}>
		<p>
			Its worlds, mods, screenshots and copies of worlds are deleted from this computer. This cannot be
			undone.
		</p>
	</Confirm>
	{#if exporting}<Export {instance} bind:open={exporting} />{/if}
{/if}

<style>
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 1rem 1.25rem;
	}
	.picture {
		position: relative;
		padding: 0;
		border: 0;
		border-radius: 1rem;
	}
	.picture > span {
		position: absolute;
		right: -0.35rem;
		bottom: -0.35rem;
		display: grid;
		place-items: center;
		width: 1.75rem;
		aspect-ratio: 1;
		border: 1px solid var(--line-strong);
		border-radius: 50%;
		background: var(--surface);
		font-size: 0.9rem;
	}
	.about {
		display: grid;
		flex: 1 1 14rem;
		justify-items: start;
		gap: 0.3rem;
		min-width: 0;
		overflow-wrap: anywhere;
	}
</style>
