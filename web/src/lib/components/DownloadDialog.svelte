<script lang="ts">
	import { bestVersion, formatBytes, newestFirst } from '#lib/content.ts';
	import { fox } from '#lib/fox/home.svelte.ts';
	import { loaderName } from '#lib/tags.ts';
	import type { Offer } from '#lib/server/projects.ts';
	import Badge from './Badge.svelte';
	import Dialog from './Dialog.svelte';
	import Field from './Field.svelte';
	import Icon from './Icon.svelte';
	import Loaders from './Loaders.svelte';
	import Select from './Select.svelte';
	// `game` and `loader` are what the visitor already chose; what has only one answer is not asked.
	type Props = { open: boolean; project: { slug: string; title: string }; offers: Offer[] } & {
		game: string;
		loader: string;
	};
	let { open = $bindable(), project, offers, game, loader }: Props = $props();
	let base = $derived(`/projects/${project.slug}`);
	let started = $state('');

	const only = (values: string[], wanted: string) =>
		values.length === 1 ? values[0]! : values.includes(wanted) ? wanted : '';
	let games = $derived(newestFirst([...new Set(offers.flatMap((o) => o.game_versions))]));
	// A loader that was chosen first can leave one Minecraft version.
	let left = $derived([
		...new Set(offers.filter((o) => loader && o.loaders.includes(loader)).flatMap((o) => o.game_versions))
	]);
	let g = $derived(only(games, game) || only(left, ''));
	let loaders = $derived(
		[...new Set(offers.filter((o) => !g || o.game_versions.includes(g)).flatMap((o) => o.loaders))].toSorted()
	);
	let l = $derived(only(loaders, loader));
	let best = $derived(g && l ? bestVersion(offers, g, l) : undefined);

	const options = (values: string[], name = (value: string) => value) => [
		{ value: '', label: 'Choose' },
		...values.map((value) => ({ value, label: name(value) }))
	];
	function choose(e: Event) {
		const { name, value } = e.target as HTMLSelectElement;
		if (name === 'game_version') game = value;
		else loader = value;
		started = '';
	}
</script>

<div class="small">
	<Dialog bind:open title="Download {project.title}">
		<div class="stack">
			<div class="pick" onchange={choose}>
				{#if games.length > 1}
					<Field label="Minecraft version">
						{#snippet control(attrs)}
							<Select
								name="game_version"
								label="Minecraft version"
								value={g}
								options={options(games)}
								{...attrs}
							/>
						{/snippet}
					</Field>
				{:else}
					<div class="given">
						<p>Minecraft version</p>
						<p><Icon name="check" />{g}</p>
					</div>
				{/if}
				{#if loaders.length > 1}
					<Field label="Loader">
						{#snippet control(attrs)}
							<Select
								name="loader"
								label="Loader"
								value={l}
								options={options(loaders, loaderName)}
								{...attrs}
							/>
						{/snippet}
					</Field>
				{:else}
					<div class="given">
						<p>Loader</p>
						<p><Icon name="check" />{loaderName(l)}</p>
					</div>
				{/if}
			</div>

			<div role="status">
				{#if best}
					<div class="best">
						<div class="row">
							<h3>{best.version_number}</h3>
							<Badge tone={best.channel === 'release' ? 'ok' : 'warn'}>{best.channel}</Badge>
							<Loaders ids={[l]} />
						</div>
						<p class="muted">{best.file.filename}, {formatBytes(best.file.size_bytes)}</p>
						{#if best.needs.length}
							<p>
								It also needs
								{#each best.needs as need, n (n)}
									{n ? ', ' : ''}{#if need.project_slug}<a
											href="/projects/{need.project_slug}?game_version={encodeURIComponent(
												g
											)}&loader={encodeURIComponent(l)}"
											onclick={() => (open = false)}
										>
											{need.project_title}
										</a>{:else}a project that is not public{/if}{/each}.
							</p>
						{/if}
						{#if started === best.file.sha512}
							<p>It is on its way. Your browser shows the progress.</p>
						{/if}
					</div>
				{:else}
					<p class="muted">Choose what you play with, and the right file appears here.</p>
				{/if}
			</div>

			{#if best}
				<a
					class="button primary"
					href="/v1/versions/{best.id}/download?sha512={best.file.sha512}"
					data-sveltekit-reload
					onclick={() => {
						started = best.file.sha512;
						fox.tell('download');
					}}
				>
					<Icon name="download" />Download {best.version_number}
				</a>
			{/if}
			<p class="more">
				<!-- Closed first: a dialog would stay over the next page. -->
				<a href="{base}/download{best ? `?version=${best.id}` : ''}" onclick={() => (open = false)}>
					Changes and other files
				</a>
				<a href="{base}/versions" onclick={() => (open = false)}>All versions</a>
			</p>
		</div>
	</Dialog>
</div>

<style>
	.small {
		--dialog: 30rem;
		display: contents;
	}
	.pick {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr));
		gap: 0.75rem;
	}
	.given p:first-child {
		font-size: var(--small);
		font-weight: 500;
	}
	.given p:last-child {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		min-height: 2.75rem;
	}
	.best {
		display: grid;
		gap: 0.5rem;
		padding: 1rem;
		border-radius: var(--radius-lg);
		background: var(--ground);
		overflow-wrap: anywhere;
	}
	h3 {
		font-size: 1.1875rem;
	}
	.more {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 0.25rem 1.5rem;
		font-size: var(--small);
	}
</style>
