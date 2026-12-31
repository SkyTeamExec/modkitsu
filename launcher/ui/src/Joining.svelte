<script lang="ts">
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import Notice from '#web/lib/components/Notice.svelte';
	import { size } from '#web/lib/fleet.ts';
	import { api } from './api.ts';
	import { act, app, joinServer, keep } from './state.svelte.ts';
	// What stands between somebody and a server: files that no site knows, or that only their maker hands out.
	let now = $derived(app.joining);
	const close = () => (app.joining = null);
	function trust() {
		if (!now) return;
		const { to, strangers } = now;
		close();
		void joinServer({ ...to, trusted: [...(to.trusted ?? []), ...strangers.map((m) => m.sha512)] });
	}
	function again() {
		if (!now) return;
		const { to } = now;
		close();
		void joinServer(to);
	}
	const addFiles = (id: string) =>
		act('add files', async () => {
			const instance = await api.addFiles({ id, kind: 'mod' });
			if (instance) keep(instance);
		});
	let mine = $derived(
		new Set(app.instances?.find((i) => i.id === now?.instance)?.items.map((i) => i.sha512) ?? [])
	);
</script>

<div class="wide">
	<Dialog
		bind:open={() => !!now, (open) => open || close()}
		title={now?.strangers.length ? 'Do you trust this server?' : 'Some mods you have to get yourself'}
	>
		{#if now?.strangers.length}
			<div class="stack">
				<Notice tone="warn">
					<p>
						{now.strangers.length === 1 ? 'This file is' : 'These files are'} not known to ModKitsu, Modrinth or
						CurseForge. Nobody but the owner of the server knows what {now.strangers.length === 1
							? 'it does'
							: 'they do'}. A mod is a program: it can read your files and your accounts.
					</p>
				</Notice>
				<ul>
					{#each now.strangers as m (m.sha512)}
						<li><Icon name="mod" /><span>{m.file}</span><small class="muted">{size(m.size)}</small></li>
					{/each}
				</ul>
				<p>Go on only if you know the owner and trust them. Without these files you cannot join.</p>
				<div class="answers">
					<button type="button" class="primary" onclick={close}>Do not download</button>
					<button type="button" class="destroy" onclick={trust}>I trust them, download</button>
				</div>
			</div>
		{:else if now?.instance}
			{const id = $derived(now.instance)}
			<div class="stack">
				<p>
					The makers of these mods only let you download them from their own page. Get each one there, add the
					files here, then press Play again.
				</p>
				<ul>
					{#each now.by_hand as m (m.sha512)}
						<li>
							<Icon name={mine.has(m.sha512) ? 'check' : 'mod'} />
							<span>{m.title || m.file}<br /><small class="muted">{m.file}</small></span>
							{#if !mine.has(m.sha512)}
								<button
									type="button"
									onclick={() =>
										api.openPage({
											url: `https://www.curseforge.com/projects/${encodeURIComponent(m.project)}`
										})}
								>
									<Icon name="open" />Open its page
								</button>
							{/if}
						</li>
					{/each}
				</ul>
				{#if app.problem}<p class="problem" role="alert">{app.problem}</p>{/if}
				<div class="answers">
					<button type="button" disabled={app.busy['add files']} onclick={() => addFiles(id)}>
						<Icon name="plus" />Add the files
					</button>
					<button type="button" class="primary" onclick={again}><Icon name="play" filled />Play</button>
				</div>
			</div>
		{/if}
	</Dialog>
</div>

<style>
	.wide {
		display: contents;
		--dialog: 36rem;
	}
	ul {
		display: grid;
		gap: 0.6rem;
		max-height: 16rem;
		padding: 0;
		overflow-y: auto;
		list-style: none;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	li span {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
</style>
