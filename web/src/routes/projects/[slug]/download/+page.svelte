<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Select from '#lib/components/Select.svelte';
	import Badge from '#lib/components/Badge.svelte';
	import Loaders from '#lib/components/Loaders.svelte';
	import Copy from '#lib/components/Copy.svelte';
	import Dependencies from '#lib/components/Dependencies.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Field from '#lib/components/Field.svelte';
	import Fox from '#lib/components/Fox.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { fox } from '#lib/fox/home.svelte.ts';
	import Side from '#lib/components/Side.svelte';
	import { formatBytes, formatDate, newestFirst } from '#lib/content.ts';
	import { loaderName } from '#lib/tags.ts';

	let { data } = $props();
	let v = $derived(data.version);
	let base = $derived(`/projects/${data.project.slug}`);
	let started = $state('');
	const any = { value: '', label: 'Any' };
	// A project can lack what the visitor filtered for: keep it selectable, so the form says what was asked.
	const withChosen = (values: string[], value: string) =>
		value && !values.includes(value) ? [value, ...values] : values;
	let wish = $derived(
		[
			data.chosen.loader && loaderName(data.chosen.loader),
			data.chosen.game_version && `Minecraft ${data.chosen.game_version}`
		]
			.filter(Boolean)
			.join(' and ')
	);
</script>

<Head title="Download {data.project.title} {v?.version_number ?? ''}" image={data.card} />

<section class="stack">
	<div class="panel choose">
		<h2>Download</h2>
		<form class="pick" data-sveltekit-reset="false" onchange={(e) => e.currentTarget.requestSubmit()}>
			<Field label="Minecraft version">
				{#snippet control(attrs)}
					<Select
						name="game_version"
						label="Minecraft version"
						value={data.chosen.game_version}
						options={[
							any,
							...withChosen(data.gameVersions, data.chosen.game_version).map((value) => ({
								value,
								label: value
							}))
						]}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<Field label="Loader">
				{#snippet control(attrs)}
					<Select
						name="loader"
						label="Loader"
						value={data.chosen.loader}
						options={[
							any,
							...withChosen(data.offers, data.chosen.loader).map((value) => ({
								value,
								label: loaderName(value)
							}))
						]}
						{...attrs}
					/>
				{/snippet}
			</Field>
			<button class="no-js">Find version</button>
		</form>
	</div>

	{#if v}
		<article>
			<header>
				<h3>{v.version_number}</h3>
				<Badge tone={v.channel === 'release' ? 'ok' : 'warn'}>{v.channel}</Badge>
				{#if v.status !== 'published'}<Badge>{v.status.replaceAll('_', ' ')}</Badge>{/if}
			</header>
			<dl>
				<div>
					<dt>Minecraft</dt>
					<dd>{newestFirst(v.game_versions).join(', ')}</dd>
				</div>
				<div>
					<dt>Loaders</dt>
					<dd><Loaders ids={v.loaders} /></dd>
				</div>
				<div>
					<dt>Runs on</dt>
					<dd><Side side={v.side} /></dd>
				</div>
				{#if v.published_at}
					<div>
						<dt>Published</dt>
						<dd><time datetime={v.published_at}>{formatDate(v.published_at)}</time></dd>
					</div>
				{/if}
			</dl>
			<ul>
				{#each v.files as file (file.sha512)}
					<li>
						<div class="file">
							<p>
								<strong>{file.filename}</strong> <span class="muted">{formatBytes(file.size_bytes)}</span>
							</p>
							<p class="muted">
								{#if file.verdict === 'clean'}No known threats found
								{:else if file.verdict === 'suspicious' && v.status === 'published'}The scan was not
									conclusive. A moderator reviewed this file.
								{:else if file.verdict === 'malicious'}Blocked: a threat was found
								{:else}Not scanned yet{/if}
							</p>
						</div>
						{#if v.status === 'published'}
							<a
								class={['button', file.is_primary && 'primary']}
								href="/v1/versions/{v.id}/download?sha512={file.sha512}"
								data-sveltekit-reload
								onclick={() => {
									started = file.filename;
									fox.tell('download');
								}}
							>
								<Icon name="download" />Download<span class="visually-hidden"> {file.filename}</span>
							</a>
						{/if}
						<div class="hash">
							<p><span class="muted">SHA-512</span> <code>{file.sha512}</code></p>
							<Copy text={file.sha512} what="SHA-512" of="of {file.filename}" />
						</div>
					</li>
				{/each}
			</ul>
		</article>

		<div role="status">
			{#if started}
				<div class="started">
					<Fox pose="carry" />
					<p>{started} is on its way. Your browser shows the progress.</p>
				</div>
			{/if}
		</div>

		{#if v.dependencies.length}
			<h3>Other projects it needs or works with</h3>
			<Dependencies items={v.dependencies} />
		{/if}
		{#if data.changelog}
			<h3>What changed</h3>
			<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized in lib/server/markdown.ts -->
			<div class="prose panel">{@html data.changelog}</div>
		{/if}
	{:else if wish}
		<EmptyState title="No version for {wish}">
			<p>Choose another version or loader above, or look at everything the team has published.</p>
			<a class="button" href="{base}/versions">See all versions</a>
		</EmptyState>
	{:else}
		<EmptyState title="Nothing to download yet"><p>The team has not published a version.</p></EmptyState>
	{/if}
</section>

<style>
	.choose {
		display: grid;
		gap: 1rem;
	}
	.pick {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
		align-items: end;
		gap: 0.75rem;
		max-width: 40rem;
	}
	h3 {
		font-size: 1rem;
		font-weight: 600;
	}
	article {
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		overflow-wrap: anywhere;
	}
	article > * {
		padding: 1rem;
	}
	article > * + * {
		border-top: 1px solid var(--line);
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem;
	}
	header h3 {
		font-size: 1.1875rem;
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr));
		gap: 0.75rem 1.5rem;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	ul {
		padding: 0;
		list-style: none;
	}
	li {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.75rem 1rem;
		padding: 1rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.hash {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1rem;
		font-size: var(--small);
	}
	.hash p {
		min-width: 0;
	}
	/* No gap for what is not there yet. */
	[role='status']:empty {
		margin-top: -1.25rem;
	}
	.started {
		display: flex;
		align-items: center;
		gap: 1.25rem;
		transition:
			opacity 0.2s,
			transform 0.2s;
		@starting-style {
			opacity: 0;
			transform: translateY(0.5rem);
		}
	}
	@media (min-width: 40rem) {
		li {
			grid-template-columns: minmax(0, 1fr) auto;
			align-items: center;
		}
		.hash {
			grid-column: 1 / -1;
		}
	}
</style>
