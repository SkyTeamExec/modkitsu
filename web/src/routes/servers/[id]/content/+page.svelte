<script lang="ts">
	import { goto, refreshAll } from '$app/navigation';
	import Badge from '#lib/components/Badge.svelte';
	import Dialog from '#lib/components/Dialog.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ProjectIcon from '#lib/components/ProjectIcon.svelte';
	import ProjectList from '#lib/components/ProjectList.svelte';
	import Select from '#lib/components/Select.svelte';
	import { change, send, size } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	const SITES: Record<string, string> = {
		modkitsu: 'ModKitsu',
		modrinth: 'Modrinth',
		curseforge: 'CurseForge'
	};
	let base = $derived(`/v1/servers/${data.server.id}/content`);
	let writes = $derived(data.server.permissions?.includes('file.write') ?? false);
	let one = $derived(data.takes ?? 'mod');
	let many = $derived(`${one}s`);
	/** What is being installed, by project. */
	let busy = $state<Record<string, boolean>>({});
	type Installed = NonNullable<typeof data.installed>[number];
	let removing = $state<Installed | null>(null);
	let typed = $state('');
	let shown = $derived(
		(data.installed ?? []).filter((i) =>
			`${i.title ?? ''} ${i.file}`.toLowerCase().includes(typed.trim().toLowerCase())
		)
	);
	let lists = $derived({
		server: shown.filter((i) => !i.client_only),
		players: shown.filter((i) => i.client_only)
	});
	let updates = $derived((data.installed ?? []).filter((i) => i.update));

	const next = $derived(
		['running', 'starting'].includes(data.server.status) ? ' Restart the server to load it.' : ''
	);
	type At = { source: string; id: string };
	const has = (at: At[]) =>
		data.installed?.some((i) => at.some((a) => a.source === i.source && a.id === i.project_id));

	async function install(at: At, title: string, version_id?: string) {
		busy[at.id] = true;
		const answer = await send<{ items: { project_id: string; client_only: boolean }[] }>(
			data.csrf,
			'POST',
			base,
			{
				...{ source: at.source, project_id: at.id },
				...(version_id && { version_id })
			}
		);
		if (answer.ok) {
			const others = answer.data.items.length - 1;
			const alone = answer.data.items.every((i) => i.client_only);
			toast(
				`${title} is installed${alone ? ' for the players' : ''}${others ? ` with ${others} more that it needs` : ''}.${alone ? '' : next}`
			);
		}
		await refreshAll();
		delete busy[at.id];
		return answer.ok;
	}
	async function updateAll() {
		for (const i of updates)
			if (!(await install({ source: i.source!, id: i.project_id! }, i.title!, i.update!.version_id))) return;
	}
	let keptBack = $state.raw<string[]>([]);
	async function share(box: HTMLInputElement) {
		const on = box.checked;
		box.disabled = true;
		const answer = await send<{ files: number; kept_back: string[] }>(
			data.csrf,
			'PUT',
			`/v1/servers/${data.server.id}/client-files`,
			{ on }
		);
		box.disabled = false;
		if (!answer.ok) return void (box.checked = !on);
		keptBack = answer.data.kept_back;
		toast(on ? `Players now get ${answer.data.files} files with the mods.` : 'Players get the mods only.');
		await refreshAll();
	}
	const search = (form: HTMLFormElement) => {
		const query = new URLSearchParams([...new FormData(form)].map(([k, v]) => [k, String(v)]));
		return goto(`?${query}`, { replaceState: true, reset: false });
	};
	const page = (n: number) =>
		`?${new URLSearchParams({ find: '1', q: data.q ?? '', source: data.source ?? '', page: String(n) })}`;
</script>

{#snippet list(items: Installed[])}
	<ul class="panel">
		{#each items as i (i.id)}
			{const name = $derived(i.title || i.file)}
			<li class={{ off: !i.enabled }}>
				<ProjectIcon icon={i.picture} type={one} />
				<div class="what">
					<strong>{name}</strong>
					<span class="muted">
						{i.source ? `${i.version} from ${SITES[i.source]}` : `${size(i.size)}, added as a file`}
					</span>
				</div>
				<div class="row acts">
					{#if writes}
						{#if i.update}
							<button
								disabled={busy[i.project_id!]}
								onclick={() => install({ source: i.source!, id: i.project_id! }, name, i.update!.version_id)}
							>
								<Icon name="download" />{busy[i.project_id!] ? 'Updating…' : `Update to ${i.update.version}`}
								<span class="visually-hidden">{name}</span>
							</button>
						{/if}
						<input
							type="checkbox"
							role="switch"
							aria-label="{name} is on"
							checked={i.enabled}
							onchange={async (e) => {
								const enabled = e.currentTarget.checked;
								if (
									await change(data.csrf, 'PATCH', base, {
										file: i.file,
										enabled,
										client_only: i.client_only
									})
								)
									toast(
										`${name} is ${enabled ? 'on' : 'off'}.${!i.client_only && next && ' Restart the server to apply it.'}`
									);
								else e.currentTarget.checked = !enabled;
							}}
						/>
						<button
							class="quiet danger"
							aria-label="Remove {name}"
							data-tip="Remove"
							onclick={() => (removing = i)}
						>
							<Icon name="trash" />
						</button>
					{:else if !i.enabled}
						<Badge>Off</Badge>
					{/if}
				</div>
			</li>
		{/each}
	</ul>
{/snippet}

{#if !data.takes}
	<EmptyState title="Vanilla takes no mods or plugins">
		<p>
			Make a server with Paper for plugins or with Fabric for mods. You can copy the world over under Files.
		</p>
		<a class="button" href="/servers/new"><Icon name="plus" />New server</a>
	</EmptyState>
{:else}
	<section class="stack" aria-labelledby="content">
		<div class="row top">
			<h2 id="content">{data.finding ? `Add ${many}` : `Installed ${many}`}</h2>
			<div class="row">
				{#if data.finding}
					<a class="button" href="?" data-sveltekit-reset="false"><Icon name="left" />Installed</a>
				{:else}
					{#if updates.length > 1 && writes}
						<button onclick={updateAll} disabled={Object.keys(busy).length > 0}>
							<Icon name="download" />Update all {updates.length}
						</button>
					{/if}
					{#if writes}
						<a class="button primary" href="?find=1" data-sveltekit-reset="false">
							<Icon name="plus" />Add {many}
						</a>
					{/if}
				{/if}
			</div>
		</div>

		{#if data.finding}
			<form
				class="find"
				role="search"
				method="GET"
				onsubmit={(e) => (e.preventDefault(), search(e.currentTarget))}
			>
				<input type="hidden" name="find" value="1" />
				<input
					type="search"
					name="q"
					value={data.q}
					placeholder="Search {many} for {data.server.game_version}"
					aria-label="Search {many}"
				/>
				<div class="site">
					<Select
						name="source"
						label="Site"
						value={data.source}
						options={[
							{ value: '', label: 'All sites' },
							...Object.entries(SITES).map(([value, label]) => ({ value, label }))
						]}
					/>
				</div>
				<button><Icon name="search" />Search</button>
			</form>
			{#if data.away?.length}
				<Notice>
					<p>
						{data.away.map((a) => SITES[a] ?? a).join(' and ')} did not answer, so its {many} are missing.
					</p>
				</Notice>
			{/if}
			{#if data.found?.length}
				<ProjectList
					items={data.found}
					lead={(item) => {
						const { href } = item as unknown as { href: string };
						return href.startsWith('/') ? { href } : { href, target: '_blank', rel: 'noopener' };
					}}
				>
					{#snippet action(item)}
						{const at = $derived((item as unknown as { sources: At[] }).sources)}
						{#if has(at)}
							<Badge tone="ok">Installed</Badge>
						{:else}
							<button disabled={busy[at[0]!.id]} onclick={() => install(at[0]!, item.title)}>
								<Icon name="download" />{busy[at[0]!.id] ? 'Installing…' : 'Install'}
								<span class="visually-hidden">{item.title}</span>
							</button>
						{/if}
					{/snippet}
				</ProjectList>
				<div class="row pages">
					{#if (data.at ?? 1) > 1}<a class="button" href={page(data.at! - 1)}>
							<Icon name="left" />Previous
						</a>{/if}
					{#if data.more}<a class="button" href={page(data.at! + 1)}>Next<Icon name="right" /></a>{/if}
				</div>
			{:else}
				<EmptyState title="Nothing found">
					<p>No {one} with this name works on {data.server.game_version}. Try another word or site.</p>
				</EmptyState>
			{/if}
		{:else if data.problem}
			<Notice tone="bad"><p>{data.problem}</p></Notice>
			<div class="row"><button onclick={() => refreshAll()}>Try again</button></div>
		{:else if data.installed?.length}
			{#if data.unchecked}<p class="muted">Whether there are newer versions could not be checked now.</p>{/if}
			{#if data.installed.length > 10}
				<input
					type="search"
					class="needs-js"
					bind:value={typed}
					placeholder="Search installed {many}"
					aria-label="Search installed {many}"
				/>
			{/if}
			{#if !lists.server.length}
				<p class="muted" role="status">
					{typed
						? `None of the ${many} of the server is called that.`
						: 'Nothing is loaded by the server itself.'}
				</p>
			{:else}{@render list(lists.server)}{/if}
			{#if lists.players.length}
				<div class="players">
					<h3>Only for players</h3>
					<p class="muted">
						Everybody who joins with the ModKitsu launcher gets these, for example to make the game run
						faster. They lie in the folder <code>client-mods</code>, which the server does not load.
					</p>
				</div>
				{@render list(lists.players)}
			{/if}
		{:else}
			<EmptyState title="No {many} yet">
				<p>
					Find {many} from ModKitsu, Modrinth and CurseForge that work on {data.server.game_version}. What
					they need is installed with them.
				</p>
				{#if writes}
					<a class="button primary" href="?find=1" data-sveltekit-reset="false">
						<Icon name="search" />Find {many}
					</a>
				{/if}
			</EmptyState>
		{/if}
		{#if !data.finding && data.shares !== undefined}
			<div class="panel sharing">
				<div>
					<h3>Scripts and settings for players</h3>
					<p class="muted">
						Whoever joins with the ModKitsu launcher also gets <code>config</code>,
						<code>defaultconfigs</code>, <code>scripts</code> and the client side of <code>kubejs</code>, so
						that the game is set up like the server. Files that look like they hold a password or token stay
						here; look through your own before you switch this on.
					</p>
				</div>
				{#if writes}
					<input
						type="checkbox"
						role="switch"
						aria-label="Give players the scripts and settings"
						checked={data.shares}
						onchange={(e) => share(e.currentTarget)}
					/>
				{:else}
					<Badge>{data.shares ? 'On' : 'Off'}</Badge>
				{/if}
				{#if keptBack.length}
					<div class="held" role="status">
						<p>Kept back:</p>
						<ul>
							{#each keptBack.slice(0, 20) as file (file)}<li><code>{file}</code></li>{/each}
						</ul>
						{#if keptBack.length > 20}<p class="muted">and {keptBack.length - 20} more</p>{/if}
					</div>
				{/if}
			</div>
		{/if}
	</section>
{/if}

<div class="small">
	<Dialog bind:open={() => !!removing, (v) => !v && (removing = null)} title="Remove this {one}?">
		<div class="stack">
			<p>
				{removing?.file} is deleted from the server{removing?.client_only
					? ', and nobody gets it any more'
					: ''}. Its settings stay under Files.
			</p>
			<div class="answers">
				<button onclick={() => (removing = null)}>Keep it</button>
				<button
					class="destroy"
					onclick={async () => {
						if (
							await change(
								data.csrf,
								'DELETE',
								`${base}?file=${encodeURIComponent(removing!.file)}&client_only=${removing!.client_only}`
							)
						)
							removing = null;
					}}
				>
					Remove
				</button>
			</div>
		</div>
	</Dialog>
</div>

<style>
	.sharing {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 1rem 1.5rem;
	}
	.sharing > :first-child {
		flex: 1 1 18rem;
	}
	.held {
		flex-basis: 100%;
		font-size: var(--small);
		overflow-wrap: anywhere;
	}
	section {
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.top {
		justify-content: space-between;
	}
	.find {
		display: flex;
		flex-wrap: wrap;
		gap: 0.6rem;
	}
	.find input {
		flex: 1 1 14rem;
		width: auto;
	}
	.site {
		flex: 0 1 11rem;
	}
	ul {
		padding: 0.25rem 1rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem 1rem;
		padding: 0.75rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	.off > :global(.project-icon),
	.off strong {
		opacity: 0.55;
	}
	.what {
		display: grid;
		flex: 1;
		min-width: 9rem;
	}
	.what strong {
		font-weight: 500;
	}
	.what .muted {
		font-size: var(--small);
	}
	.players {
		margin-top: 0.75rem;
	}
	.pages {
		justify-content: center;
	}
	.small {
		--dialog: 30rem;
	}
</style>
