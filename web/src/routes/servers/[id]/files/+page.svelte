<script lang="ts">
	import { refreshAll } from '$app/navigation';
	import Dialog from '#lib/components/Dialog.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { change, send, size } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	const EDITABLE = 1024 * 1024;
	let id = $derived(data.server.id);
	let writes = $derived(data.server.permissions?.includes('file.write') ?? false);
	let crumbs = $derived(data.path.split('/').filter(Boolean));
	let entries = $derived(
		[...data.files].sort((a, b) => Number(b.dir) - Number(a.dir) || a.name.localeCompare(b.name))
	);
	const join = (name: string) => [...crumbs, name].join('/');
	const content = (path: string) => `/v1/servers/${id}/files/content?path=${encodeURIComponent(path)}`;
	const folder = (path: string) => `?path=${encodeURIComponent(path)}`;
	const op = (body: object) => change(data.csrf, 'POST', `/v1/servers/${id}/files`, body);

	let editing = $state<{ path: string; text: string } | null>(null);
	let asking = $state<{
		title: string;
		label: string;
		value: string;
		done: (value: string) => unknown;
	} | null>(null);
	let doomed = $state<string | null>(null);
	let uploading = $state('');

	async function edit(path: string) {
		const response = await fetch(content(path));
		if (!response.ok) return toast('The file could not be read.');
		const bytes = await response.arrayBuffer();
		try {
			editing = { path, text: new TextDecoder('utf-8', { fatal: true }).decode(bytes) };
		} catch {
			toast('This is not a text file. Download it instead.');
		}
	}

	async function save() {
		const { path, text } = editing!;
		if ((await send(data.csrf, 'PUT', content(path), text)).ok) {
			editing = null;
			toast('Saved. The server reads most settings when it starts.');
			await refreshAll();
		}
	}

	async function upload(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		for (const file of input.files ?? []) {
			uploading = file.name;
			if (!(await send(data.csrf, 'PUT', content(join(file.name)), file)).ok) break;
		}
		uploading = '';
		input.value = '';
		await refreshAll();
	}
</script>

<section class="stack" aria-labelledby="files">
	<h2 id="files">Files</h2>
	<nav class="row" aria-label="Folder">
		<a href={folder('')}>{data.server.name}</a>
		{#each crumbs as name, i (i)}<span aria-hidden="true">/</span><a
				href={folder(crumbs.slice(0, i + 1).join('/'))}
			>
				{name}
			</a>{/each}
	</nav>
	{#if data.problem}
		<p role="alert">{data.problem}</p>
		<div class="row"><button onclick={() => refreshAll()}>Try again</button></div>
	{:else}
		{#if writes}
			<div class="row">
				<label class="button primary">
					<Icon name="plus" />Upload files
					<input class="visually-hidden" type="file" multiple onchange={upload} />
				</label>
				<button
					onclick={() =>
						(asking = {
							title: 'New folder',
							label: 'Name',
							value: '',
							done: (v) => op({ op: 'mkdir', path: join(v) })
						})}
				>
					New folder
				</button>
				<span role="status">{uploading && `Uploading ${uploading}…`}</span>
			</div>
		{/if}
		<ul class="panel">
			{#each entries as f (f.name)}
				<li class="row">
					<span class="name">
						{#if f.dir}
							<Icon name="folder" /><a href={folder(join(f.name))}>{f.name}</a>
						{:else}
							{f.name}{#if f.link}
								(link){/if}
						{/if}
					</span>
					<span class="muted">{f.dir ? '' : size(f.size)}</span>
					<span class="row acts">
						{#if !f.dir && !f.link}
							{#if writes && f.size <= EDITABLE}
								<button class="quiet" onclick={() => edit(join(f.name))}>
									Edit<span class="visually-hidden"> {f.name}</span>
								</button>
							{/if}
							<a class="button quiet" href={content(join(f.name))} download={f.name}>
								Download<span class="visually-hidden"> {f.name}</span>
							</a>
						{/if}
						{#if writes}
							{#if f.name.toLowerCase().endsWith('.zip')}
								<button class="quiet" onclick={() => op({ op: 'unzip', path: join(f.name), to: data.path })}>
									Extract<span class="visually-hidden"> {f.name}</span>
								</button>
							{:else}
								<button
									class="quiet"
									onclick={() => op({ op: 'zip', paths: [join(f.name)], to: join(`${f.name}.zip`) })}
								>
									Compress<span class="visually-hidden"> {f.name}</span>
								</button>
							{/if}
							<button
								class="quiet"
								onclick={() =>
									(asking = {
										title: `Rename ${f.name}`,
										label: 'New name',
										value: f.name,
										done: (v) => op({ op: 'rename', path: join(f.name), to: join(v) })
									})}
							>
								Rename<span class="visually-hidden"> {f.name}</span>
							</button>
							<button class="quiet" onclick={() => (doomed = f.name)}>
								Delete<span class="visually-hidden"> {f.name}</span>
							</button>
						{/if}
					</span>
				</li>
			{:else}
				<li class="muted">This folder is empty.</li>
			{/each}
		</ul>
	{/if}
</section>

<Dialog bind:open={() => !!editing, (v) => !v && (editing = null)} title={editing?.path ?? 'File'}>
	{#if editing}
		<div class="stack">
			<textarea aria-label="Content of the file" rows="22" spellcheck="false" bind:value={editing.text}
			></textarea>
			<div class="row"><button class="primary" onclick={save}>Save</button></div>
		</div>
	{/if}
</Dialog>

<Dialog bind:open={() => !!asking, (v) => !v && (asking = null)} title={asking?.title ?? ''}>
	{#if asking}
		<form
			class="stack"
			onsubmit={async (e) => {
				e.preventDefault();
				if (await asking!.done(asking!.value.trim())) asking = null;
			}}
		>
			<Field label={asking.label}>
				{#snippet control(props)}<input
						required
						pattern="[^\/\\]+"
						{...props}
						bind:value={asking!.value}
					/>{/snippet}
			</Field>
			<div class="row"><button class="primary">Save</button></div>
		</form>
	{/if}
</Dialog>

<Dialog bind:open={() => !!doomed, (v) => !v && (doomed = null)} title="Delete {doomed}?">
	<div class="stack">
		<p>It is removed from the node for good.</p>
		<div class="row">
			<button
				class="danger"
				onclick={async () => (await op({ op: 'delete', paths: [join(doomed!)] })) && (doomed = null)}
			>
				Delete
			</button>
			<button onclick={() => (doomed = null)}>Keep it</button>
		</div>
	</div>
</Dialog>

<style>
	ul {
		padding-block: 0.25rem;
		list-style: none;
	}
	li {
		min-height: 2.75rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.name {
		flex: 1;
		min-width: 10rem;
		display: flex;
		align-items: center;
		gap: 0.5rem;
		overflow-wrap: anywhere;
	}
	.acts {
		gap: 0.15rem;
	}
	textarea {
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		white-space: pre;
	}
</style>
