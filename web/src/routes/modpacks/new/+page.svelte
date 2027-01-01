<script lang="ts">
	import Field from '#lib/components/Field.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import { conflicts, mrpack, pick, runs, zip, type Picked, type Release } from '#lib/modpack.ts';

	const LOADERS = [
		['fabric', 'Fabric'],
		['quilt', 'Quilt'],
		['neoforge', 'NeoForge'],
		['forge', 'Forge']
	] as const;
	type Found = { id: string; title: string; summary: string; sources: { id: string }[] };

	let name = $state('My modpack');
	let loader = $state('fabric');
	let game = $state('');
	let games = $state<string[]>([]);
	let words = $state('');
	let found = $state<Found[]>();
	let chosen = $state<Picked[]>([]);
	let busy = $state(false);
	let problem = $state('');
	let clashes = $derived(conflicts(chosen));

	async function get<T>(path: string): Promise<T> {
		const answer = await fetch(path);
		const body = await answer.json().catch(() => undefined);
		if (!answer.ok) throw new Error(body?.detail ?? 'That did not work. Try again.');
		return body as T;
	}
	/** One thing at a time, with what went wrong said on the page. */
	async function run(work: () => Promise<void>) {
		if (busy) return;
		busy = true;
		problem = '';
		try {
			await work();
		} catch (e) {
			problem = (e as Error).message;
		} finally {
			busy = false;
		}
	}

	$effect(() => {
		const of = loader;
		get<{ items: string[] }>(`/v1/loaders/${of}/games`).then(
			(answer) => {
				if (of !== loader) return;
				games = answer.items;
				if (!games.includes(game)) change(games[0] ?? '');
			},
			(e: Error) => (problem = e.message)
		);
	});

	/** With another version or loader, each mod that was asked for is looked up anew. */
	function change(to: string) {
		game = to;
		found = undefined;
		const asked = chosen.filter((p) => p.asked);
		if (!asked.length) return;
		void run(async () => {
			chosen = [];
			const missing: string[] = [];
			for (const p of asked) if (!(await add(p.id, p.title, true))) missing.push(p.title);
			if (missing.length) problem = `Not there for this version: ${missing.join(', ')}.`;
		});
	}

	/** Adds a mod and what it needs; false if it has no file for this version and loader. */
	async function add(id: string, title: string, asked: boolean): Promise<boolean> {
		const there = chosen.find((p) => p.id === id);
		if (there) {
			there.asked ||= asked;
			return true;
		}
		const query = new URLSearchParams({ game_version: game });
		const { items } = await get<{ items: Release[] }>(
			`/v1/content/modrinth/projects/${id}/versions?${query}`
		);
		const release = pick(items, loader);
		if (!release) return false;
		chosen.push({ id, title, asked, release });
		for (const need of release.dependencies) {
			if (need.kind !== 'required' || !need.project_id || chosen.some((p) => p.id === need.project_id))
				continue;
			const about = await get<{ title: string }>(`/v1/content/modrinth/projects/${need.project_id}`);
			if (!(await add(need.project_id, about.title, false)))
				problem = `${title} needs ${about.title}, which is not there for this version.`;
		}
		return true;
	}

	/** Takes one out, and what only it needed. */
	function remove(id: string) {
		chosen = chosen.filter((p) => p.id !== id);
		for (;;) {
			const needed = new Set(
				chosen.flatMap((p) =>
					p.release.dependencies.filter((d) => d.kind === 'required').map((d) => d.project_id)
				)
			);
			const kept = chosen.filter((p) => p.asked || needed.has(p.id));
			if (kept.length === chosen.length) return;
			chosen = kept;
		}
	}

	function search(e: SubmitEvent) {
		e.preventDefault();
		const query = new URLSearchParams([
			['source', 'modrinth'],
			['type', 'mod'],
			['q', words.trim()],
			['game_version', game],
			...runs(loader).map((one): [string, string] => ['loader', one])
		]);
		void run(async () => {
			found = (await get<{ items: Found[] }>(`/v1/content/search?${query}`)).items;
		});
	}

	const save = () =>
		run(async () => {
			const { build } = await get<{ build: string }>(
				`/v1/loaders/${loader}/build?${new URLSearchParams({ game_version: game })}`
			);
			const pack = zip(
				'modrinth.index.json',
				mrpack(name.trim(), game, loader, build, $state.snapshot(chosen))
			);
			const link = document.createElement('a');
			link.href = URL.createObjectURL(new Blob([pack], { type: 'application/x-modrinth-modpack+zip' }));
			link.download = `${name.trim().replace(/[^\w -]+/g, '') || 'modpack'}.mrpack`;
			link.click();
			URL.revokeObjectURL(link.href);
		});
</script>

<Head title="Make a modpack" />

<div class="stack">
	<h1>Make a modpack</h1>
	<p>
		Choose mods from Modrinth. What they need is added, and the file you download opens in ModKitsu Launcher.
	</p>
	<noscript><p>This page needs JavaScript.</p></noscript>
	<div class="choices">
		<Field label="Name">
			{#snippet control(own)}<input bind:value={name} required maxlength="64" {...own} />{/snippet}
		</Field>
		<Field label="Mod loader">
			{#snippet control(own)}
				<select bind:value={loader} disabled={busy} {...own}>
					{#each LOADERS as [id, label] (id)}<option value={id}>{label}</option>{/each}
				</select>
			{/snippet}
		</Field>
		<Field label="Minecraft version">
			{#snippet control(own)}
				<select value={game} disabled={busy} onchange={(e) => change(e.currentTarget.value)} {...own}>
					{#each games as v (v)}<option value={v}>{v}</option>{/each}
				</select>
			{/snippet}
		</Field>
	</div>

	{#if problem}<p class="problem" role="alert">{problem}</p>{/if}

	<div class="columns">
		<section class="stack" aria-labelledby="add">
			<h2 id="add">Add mods</h2>
			<form class="row" onsubmit={search} role="search">
				<input
					type="search"
					aria-label="Search mods"
					placeholder="Search mods"
					bind:value={words}
					maxlength="200"
				/>
				<button class="primary" disabled={busy || !game}>Search</button>
			</form>
			{#if found?.length}
				<ul class="panel">
					{#each found as mod (mod.id)}
						{const id = $derived(mod.sources[0]!.id)}
						{const added = $derived(chosen.some((p) => p.id === id))}
						<li>
							<span class="about"><strong>{mod.title}</strong><span class="muted">{mod.summary}</span></span>
							<button
								type="button"
								disabled={busy || added}
								onclick={() =>
									run(async () => {
										if (!(await add(id, mod.title, true)))
											problem = `${mod.title} has no file for this version and loader.`;
									})}
							>
								{added ? 'Added' : 'Add'}<span class="visually-hidden"> {mod.title}</span>
							</button>
						</li>
					{/each}
				</ul>
			{:else if found}
				<p class="muted">Nothing found for this version and loader.</p>
			{/if}
		</section>

		<section class="stack" aria-labelledby="pack">
			<h2 id="pack">In your pack ({chosen.length})</h2>
			{#each clashes as [a, b] (a + b)}
				<p class="problem" role="alert">{a} does not work together with {b}. Remove one of them.</p>
			{/each}
			{#if chosen.length}
				<ul class="panel">
					{#each chosen as p (p.id)}
						<li>
							<span class="about">
								<strong>{p.title}</strong>
								<span class="muted">{p.release.version_number}{p.asked ? '' : ', needed by another'}</span>
							</span>
							<button
								type="button"
								class="quiet danger"
								disabled={busy}
								onclick={() => remove(p.id)}
								data-tip="Remove"
							>
								<Icon name="trash" /><span class="visually-hidden">Remove {p.title}</span>
							</button>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="muted">Nothing yet. Search for a mod and add it.</p>
			{/if}
			<div>
				<button
					type="button"
					class="primary"
					disabled={busy || !chosen.length || !!clashes.length || !name.trim()}
					onclick={save}
				>
					Download modpack
				</button>
			</div>
		</section>
	</div>
</div>

<style>
	.choices {
		display: grid;
		gap: 0.75rem;
		grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
	}
	.columns {
		display: grid;
		gap: 1.5rem;
		grid-template-columns: repeat(auto-fit, minmax(min(22rem, 100%), 1fr));
		align-items: start;
	}
	h2 {
		font-size: 1.125rem;
	}
	form input {
		flex: 1;
		min-width: 0;
	}
	ul {
		padding: 0.25rem 1rem;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		padding-block: 0.6rem;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.about {
		display: grid;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.about .muted {
		font-size: var(--small);
	}
	.problem {
		color: var(--bad);
	}
</style>
