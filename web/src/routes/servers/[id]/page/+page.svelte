<script lang="ts">
	import Copy from '#lib/components/Copy.svelte';
	import Field from '#lib/components/Field.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import ServerArt from '#lib/components/ServerArt.svelte';
	import { change } from '#lib/fleet.ts';
	import { toast } from '#lib/toast.svelte.ts';

	let { data } = $props();
	let s = $derived(data.server);
	let p = $derived(data.page);
	let may = $derived(!!s.permissions?.includes('startup'));
	let link = $derived(`${data.origin}/play/${p.code}`);
	let asked = $state<boolean>();
	let open = $derived(asked ?? p.public);
	let busy = $state(false);
	const KINDS = [
		{ kind: 'icon', label: 'Icon', hint: 'Square, at least 256 pixels wide.' },
		{ kind: 'banner', label: 'Banner', hint: 'Wide, at best 1280 by 360 pixels.' }
	] as const;

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		busy = true;
		const form = new FormData(e.currentTarget as HTMLFormElement);
		const text = (name: string) => String(form.get(name) ?? '').trim();
		const done = await change(data.csrf, 'PUT', `/v1/servers/${s.id}/page`, {
			public: form.get('public') === 'on',
			...{ title: text('title'), description: text('description'), discord: text('discord') },
			// Not asked for while players come through the relay.
			...{ website: text('website'), address: form.has('address') ? text('address') : p.address },
			links: text('links').split(/\s+/).filter(Boolean)
		});
		busy = false;
		if (!done) return;
		asked = undefined;
		toast(p.public ? 'Saved. Your server is on the list while it runs.' : 'Saved');
	}

	async function draw(kind: string, input: HTMLInputElement) {
		const file = input.files?.[0];
		if (!file) return;
		if (await change(data.csrf, 'PUT', `/v1/servers/${s.id}/pictures/${kind}`, file)) toast('Picture saved');
		input.value = '';
	}
	const undraw = (kind: string) => change(data.csrf, 'DELETE', `/v1/servers/${s.id}/pictures/${kind}`);
	const renew = async () => {
		if (await change(data.csrf, 'POST', `/v1/servers/${s.id}/page/code`)) toast('The link before is gone');
	};
</script>

<div class="stack">
	{#if p.hidden}
		<Notice tone="bad">
			<p>
				An administrator took this server off the public list. Only its members can join until it is back.
			</p>
		</Notice>
	{/if}
	<section class="panel" aria-labelledby="invite">
		<h2 id="invite">Invitation link</h2>
		<p class="muted">
			{p.public
				? 'Opens the page of your server, where anybody can start to play.'
				: 'Opens the page of your server. To join, people also have to be on its list of members.'}
		</p>
		<div class="row">
			<code>{link}</code>
			<Copy text={link} what="Link" />
			<a class="button" href="/play/{p.code}"><Icon name="open" />Open</a>
			{#if may}
				<button
					class="quiet"
					data-confirm="Make a new link? The one before stops working."
					data-action="Make a new link"
					onclick={renew}
				>
					New link
				</button>
			{/if}
		</div>
	</section>

	{#if may}
		<section class="panel" aria-labelledby="pictures">
			<h2 id="pictures">Pictures</h2>
			<div class="pictures">
				{#each KINDS as { kind, label, hint } (kind)}
					<div class="picture">
						<div class={kind}><ServerArt {kind} id={p.id} name={p.title} src={p[kind]} /></div>
						<div class="row">
							<div class="button choose">
								<Icon name="upload" />{label}
								<input
									type="file"
									accept="image/png,image/jpeg,image/gif"
									aria-label="Choose the {label.toLowerCase()}"
									onchange={(e) => draw(kind, e.currentTarget)}
								/>
							</div>
							{#if p[kind]}
								<button class="quiet" onclick={() => undraw(kind)}>
									<Icon name="trash" />Remove<span class="visually-hidden"> {label.toLowerCase()}</span>
								</button>
							{/if}
						</div>
						<p class="muted">{hint}</p>
					</div>
				{/each}
			</div>
			<p class="muted">Without your own, ModKitsu draws one for you.</p>
		</section>

		{#key s.id}
			<form class="stack" onsubmit={save}>
				<section class="panel" aria-labelledby="about">
					<h2 id="about">About your server</h2>
					<label class="switch">
						<span>
							<strong>Public</strong>
							<span class="muted">
								{open
									? 'Everybody sees it in the server list while it runs, and can join.'
									: 'It is in no list. Only people you add under Members can join.'}
							</span>
						</span>
						<input
							type="checkbox"
							role="switch"
							name="public"
							checked={open}
							onchange={(e) => (asked = e.currentTarget.checked)}
						/>
					</label>
					<Field label="Title">
						{#snippet control(props)}
							<input name="title" required={open} maxlength="80" value={p.title} {...props} />
						{/snippet}
					</Field>
					<Field label="Description" hint="What is played here, and what the rules are.">
						{#snippet control(props)}
							<textarea
								name="description"
								required={open}
								maxlength="2000"
								rows="6"
								value={p.description}
								{...props}></textarea>
						{/snippet}
					</Field>
					{#if !s.relay}
						<Field
							label="Address"
							hint="A domain or public IP, with the port if it is not 25565. Whoever knows it can join without ModKitsu, so for a private server also turn on the whitelist under Game settings, or use the relay."
						>
							{#snippet control(props)}
								<input name="address" required={open} maxlength="260" value={p.address} {...props} />
							{/snippet}
						</Field>
					{/if}
				</section>
				<section class="panel" aria-labelledby="community">
					<h2 id="community">Community</h2>
					<Field
						label="Discord"
						hint="An invitation that does not run out, like https://discord.gg/name. Optional."
					>
						{#snippet control(props)}
							<input name="discord" type="url" maxlength="200" value={p.discord} {...props} />
						{/snippet}
					</Field>
					<Field label="Website" hint="Optional.">
						{#snippet control(props)}
							<input name="website" type="url" maxlength="300" value={p.website} {...props} />
						{/snippet}
					</Field>
					<Field label="Social media" hint="At most 5 links, one on each line. Optional.">
						{#snippet control(props)}
							<textarea name="links" rows="3" value={p.links.join('\n')} {...props}></textarea>
						{/snippet}
					</Field>
				</section>
				<div class="row"><button class="primary" disabled={busy}>Save changes</button></div>
			</form>
		{/key}
	{:else}
		<p class="muted">Your role does not allow changing this page.</p>
	{/if}
</div>

<style>
	section {
		display: grid;
		gap: 1rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.switch {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 1.5rem;
		cursor: pointer;
	}
	.switch strong {
		display: block;
		font-weight: 500;
	}
	.switch input {
		flex: none;
	}
	.muted {
		font-size: var(--small);
	}
	code {
		overflow-wrap: anywhere;
	}
	.pictures {
		display: grid;
		gap: 1.25rem;
	}
	.picture {
		display: grid;
		align-content: end;
		gap: 0.6rem;
	}
	.icon {
		--size: 7rem;
	}
	.banner {
		overflow: hidden;
		max-width: 32rem;
		aspect-ratio: 32 / 9;
		border-radius: var(--radius-lg);
	}
	.choose {
		position: relative;
	}
	.choose:has(:focus-visible) {
		outline: var(--focus);
		outline-offset: 2px;
	}
	.choose input {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		opacity: 0;
		cursor: pointer;
	}
	@container (min-width: 44rem) {
		.pictures {
			grid-template-columns: auto minmax(0, 1fr);
			gap: 2rem;
		}
	}
</style>
