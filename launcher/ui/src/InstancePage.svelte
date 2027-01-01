<script lang="ts">
	import { untrack } from 'svelte';
	import Badge from '#web/lib/components/Badge.svelte';
	import Drop from '#web/lib/components/Drop.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import { menu } from '#web/lib/popup.ts';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Bisect as Search, type Kind, type Source } from './api.ts';
	import Bisect from './Bisect.svelte';
	import Confirm from './Confirm.svelte';
	import Content from './Content.svelte';
	import Export from './Export.svelte';
	import Face from './Face.svelte';
	import Lan from './Lan.svelte';
	import Logs from './Logs.svelte';
	import Options from './Options.svelte';
	import PlayButton from './PlayButton.svelte';
	import Restore from './Restore.svelte';
	import Screenshots from './Screenshots.svelte';
	import Share from './Share.svelte';
	import { act, app, back, go, instanceOf, keep, reload } from './state.svelte.ts';
	import Tabs from './Tabs.svelte';
	import { duration, SITES, what } from './words.ts';
	import Worlds from './Worlds.svelte';
	let { id }: { id: string } = $props();

	let instance = $derived(instanceOf(id));
	let tab = $state<'content' | 'worlds' | 'screenshots' | 'logs' | 'options'>('content');
	let kind = $state<Kind>(untrack(() => (instance?.loader === 'vanilla' ? 'resourcepack' : 'mod')));
	let deleting = $state(false);
	let exporting = $state(false);
	let restoring = $state(false);
	let sharing = $state(false);
	let friends = $state(false);
	/** The owner of the code it was copied from changed it since. */
	let news = $state(false);
	let followed = $derived(instance?.share);
	$effect(() => {
		const from = followed;
		news = false;
		if (!from) return;
		// Without a connection, or once it is no longer shared, there is nothing to say.
		api.shared({ code: from.code }).then(
			({ entry }) => (news = entry.revision > from.revision),
			() => {}
		);
	});
	const follow = () =>
		act(`install ${id}`, async () => {
			keep(await api.adopt({ code: followed!.code, into: id }));
			toast('Up to date');
		});
	let search = $state<Search | null>(null);
	$effect(() => void api.bisect({ id }).then((found) => (search = found)));
	const halve = () =>
		act('bisect', async () => {
			search = await api.bisectStart({ id });
			keep(await api.instance({ id }));
		});
	const copy = () =>
		act(`copy ${id}`, async () => {
			const made = await api.duplicate({ id });
			keep(made);
			go({ page: 'instance', id: made.id });
			toast('Instance copied');
		});
	const shortcut = () =>
		act('shortcut', async () => {
			await api.shortcut({ id });
			toast('A shortcut is on your desktop');
		});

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
	/** How often worlds came, so that the list of them is read again. */
	let worlds = $state(0);
	const take = (files: File[]) =>
		act('files', async () => {
			const names: string[] = [];
			const refused: unknown[] = [];
			for (const file of files) {
				try {
					const was = await api.dropFile(id, file.name, await file.arrayBuffer());
					if ('world' in was) {
						names.push(was.world);
						worlds++;
						tab = 'worlds';
					} else {
						names.push(file.name);
						kind = was.file;
						tab = 'content';
					}
				} catch (cause) {
					// The others may be fine.
					refused.push(cause);
				}
			}
			const now = await api.recognise({ id }).catch(() => api.instance({ id }));
			keep(now);
			const title = now.items.find((i) => i.file === names[0])?.title ?? names[0];
			if (names.length) toast(names.length === 1 ? `${title} added` : `${names.length} files added`);
			if (refused.length) throw refused.join(' ');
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
				{#if id in app.games}
					<button type="button" onclick={() => (friends = true)}>
						<Icon name="people" />Play with friends
					</button>
				{/if}
				<button type="button" onclick={() => act('folder', () => api.openFolder({ id, folder: '' }))}>
					<Icon name="folder" />Folder
				</button>
				<button type="button" class="quiet" aria-label="More" popovertarget="instance-more">
					<Icon name="more" />
				</button>
				<div id="instance-more" class="pop menu" popover="auto" ontoggle={menu}>
					<button type="button" popovertarget="instance-more" popovertargetaction="hide" onclick={repair}>
						<Icon name="check" />Check and repair files
					</button>
					<button
						type="button"
						popovertarget="instance-more"
						popovertargetaction="hide"
						onclick={() => (exporting = true)}
					>
						<Icon name="upload" />Export as modpack
					</button>
					<button type="button" popovertarget="instance-more" popovertargetaction="hide" onclick={copy}>
						<Icon name="copy" />Duplicate
					</button>
					<button
						type="button"
						popovertarget="instance-more"
						popovertargetaction="hide"
						onclick={() => (sharing = true)}
					>
						<Icon name="people" />Share with a code
					</button>
					<button type="button" popovertarget="instance-more" popovertargetaction="hide" onclick={shortcut}>
						<Icon name="link" />Shortcut on the desktop
					</button>
					<button
						type="button"
						popovertarget="instance-more"
						popovertargetaction="hide"
						onclick={() => (restoring = true)}
					>
						<Icon name="history" />Restore points
					</button>
					{#if instance.items.some((i) => i.kind === 'mod')}
						<button type="button" popovertarget="instance-more" popovertargetaction="hide" onclick={halve}>
							<Icon name="search" />Find the mod that breaks it
						</button>
					{/if}
					{#if instance.pack}
						{const pack = $derived(instance.pack)}
						<button
							type="button"
							popovertarget="instance-more"
							popovertargetaction="hide"
							onclick={() => openPack(pack)}
						>
							<Icon name="modpack" />Its modpack on {SITES[pack.source]}
						</button>
					{/if}
					<button
						class="danger"
						type="button"
						popovertarget="instance-more"
						popovertargetaction="hide"
						onclick={() => (deleting = true)}
					>
						<Icon name="trash" />Delete
					</button>
				</div>
			</div>
		</header>
		{#if news}
			<section class="panel news" role="status">
				<p>What it was copied from has changed.</p>
				<button
					type="button"
					class="primary"
					disabled={id in app.games || app.busy[`install ${id}`]}
					onclick={follow}
				>
					Get the changes
				</button>
			</section>
		{/if}
		<Bisect {instance} bind:search />
		<Tabs
			label="Parts of this instance"
			bind:at={tab}
			tabs={[
				['content', 'Content', instance.items.length],
				['worlds', 'Worlds'],
				['screenshots', 'Screenshots'],
				['logs', 'Logs'],
				['options', 'Options']
			]}
		/>
		{#if tab === 'content'}<Content {instance} bind:kind />
		{:else if tab === 'worlds'}{#key worlds}<Worlds {instance} />{/key}
		{:else if tab === 'screenshots'}<Screenshots {instance} />
		{:else if tab === 'logs'}<Logs
				{instance}
				onoptions={() => (tab = 'options')}
				onrepair={repair}
				onhalve={halve}
			/>
		{:else}<Options {instance} />{/if}
	</div>
	{#if tab !== 'options'}
		<Drop
			title="Drop to add to {instance.name}"
			about="Mods, resource packs, shaders and worlds, as .jar or .zip"
			ends={['.jar', '.zip', '.mrpack']}
			closed={id in app.games
				? 'Close the game to change its files'
				: app.busy.files
					? 'The files before are still being added'
					: undefined}
			{take}
		/>
	{/if}
	<Confirm bind:open={deleting} title="Delete {instance.name}?" yes="Delete for good" destroy onyes={remove}>
		<p>
			Its worlds, mods, screenshots and copies of worlds are deleted from this computer. This cannot be
			undone.
		</p>
	</Confirm>
	<Restore {instance} bind:open={restoring} />
	{#if sharing}<Share {instance} bind:open={sharing} />{/if}
	{#if friends}<Lan {id} bind:open={friends} />{/if}
	{#if exporting}<Export {instance} bind:open={exporting} />{/if}
{/if}

<style>
	.news {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		padding: 0.75rem 1rem;
	}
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
