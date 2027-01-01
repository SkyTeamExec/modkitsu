<script lang="ts">
	import Copy from '#web/lib/components/Copy.svelte';
	import Dialog from '#web/lib/components/Dialog.svelte';
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import LogView from '#web/lib/components/LogView.svelte';
	import type { Finding } from '#web/lib/log.ts';
	import Select from '#web/lib/components/Select.svelte';
	import { plain } from '#web/lib/log.ts';
	import { api, type Instance } from './api.ts';
	import { enter, open } from './kit/pages.svelte.ts';
	import { act, app, go } from './state.svelte.ts';
	let {
		instance,
		onoptions,
		onrepair,
		onhalve
	}: { instance: Instance; onoptions: () => void; onrepair: () => void; onhalve: () => void } = $props();
	/** The button beside what the check found. */
	function fix({ id: found, add }: Finding) {
		if (add)
			return {
				label: `Look for ${add}`,
				run: () => go({ page: 'discover', kind: 'mod', into: id, words: add })
			};
		if (found === 'memory' || found === 'java') return { label: 'Open the options', run: onoptions };
		if (found === 'broken') return { label: 'Check and repair files', run: onrepair };
		if (
			['mixin', 'suspect', 'thrown'].includes(found) &&
			instance.items.filter((i) => i.kind === 'mod' && i.on).length > 1
		)
			return { label: 'Find the mod that breaks it', run: onhalve };
		return undefined;
	}
	let id = $derived(instance.id);
	let names = $state<string[]>();
	let name = $state('');
	let text = $state('');
	let file = $derived(name.replace(/^.*\//, ''));
	let sharing = $state(false);
	/** The page of the log that was shared last. */
	let shared = $state('');

	// Again when a game starts or ends.
	$effect(() => {
		void (id in app.games);
		act(`logs ${id}`, async () => {
			names = await api.logs({ id });
			name = names[0] ?? '';
		});
	});
	async function read() {
		if (name) text = plain(await api.log({ id, name }).catch(String));
	}
	$effect(() => void read());

	const share = () =>
		act('share', async () => {
			const answer = await fetch('/v1/logs', {
				method: 'POST',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify({ title: `${instance.name.slice(0, 60)}, ${file}`.slice(0, 100), text })
			}).catch(() => undefined);
			const said = (await answer?.json().catch(() => ({}))) as { id?: string; detail?: string } | undefined;
			if (!answer?.ok || !said?.id) {
				sharing = false;
				throw said?.detail ? `ModKitsu refused: ${said.detail}.` : 'The log did not arrive. Try again soon.';
			}
			shared = `/logs/${said.id}`;
		});
</script>

{#if names?.length}
	<div class="bar">
		{#key names}
			<div class="pick" onchange={(e) => (name = (e.target as HTMLSelectElement).value)}>
				<Select
					name="log"
					label="Log"
					value={name}
					options={names.map((n) => ({ value: n, label: n.replace(/^logs\//, '') }))}
				/>
			</div>
		{/key}
		<button type="button" onclick={read}><Icon name="history" />Read again</button>
		<button type="button" onclick={() => act('folder', () => api.openFolder({ id, folder: 'logs' }))}>
			<Icon name="folder" />Folder
		</button>
	</div>
	<LogView {text} {name} {fix}>
		{#snippet actions()}
			<Copy {text} what="Log" label="Copy" />
			<button type="button" disabled={!text} onclick={() => ((shared = ''), (sharing = true))}>
				<Icon name="link" />Share
			</button>
		{/snippet}
	</LogView>
	<p class="muted">What the game uses to sign in is left out. Your name and folders can still be in a log.</p>
{:else if names}
	<EmptyState title="No logs yet"><p>The game writes one each time you play.</p></EmptyState>
{/if}

<div class="small">
	<Dialog bind:open={sharing} title={shared ? 'Your log is shared' : `Share ${file}`}>
		<div class="stack">
			{#if shared}
				<p>Send this link to whoever helps you.</p>
				<input
					readonly
					aria-label="Link"
					value={app.site + shared}
					onfocus={(e) => e.currentTarget.select()}
				/>
				<p class="muted">You find it again under Library, Shared logs, and can delete it there.</p>
				<div class="answers">
					<button type="button" onclick={() => ((sharing = false), void open(shared))}>Look at it</button>
					<Copy text={app.site + shared} what="Link" label="Copy link" />
				</div>
			{:else}
				<p>
					Whoever has the link can read this log. ModKitsu leaves out tokens, mail and internet addresses, and
					your name in folders. The name you play with, your mods and what was said in the chat stay in it.
				</p>
				<p>It is deleted by itself after three months.</p>
				<div class="answers">
					<button type="button" onclick={() => (sharing = false)}>Cancel</button>
					{#if app.me}
						<button type="button" class="primary" disabled={app.busy.share} onclick={share}>
							{app.busy.share ? 'Sharing' : 'Share log'}
						</button>
					{:else}
						<button type="button" class="primary" disabled={app.busy.site} onclick={enter}>
							{app.busy.site ? 'Go on in your browser' : 'Sign in to ModKitsu'}
						</button>
					{/if}
				</div>
			{/if}
		</div>
	</Dialog>
</div>

<style>
	.bar {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem;
	}
	.pick {
		flex: 1 1 14rem;
	}
	.small {
		display: contents;
		--dialog: 32rem;
	}
</style>
