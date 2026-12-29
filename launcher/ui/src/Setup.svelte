<script lang="ts">
	import Dialog from '#web/lib/components/Dialog.svelte';
	import Fox from '#web/lib/components/Fox.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import Logo from '#web/lib/components/Logo.svelte';
	import Notice from '#web/lib/components/Notice.svelte';
	import Sky from '#web/lib/components/Sky.svelte';
	import { LEGAL } from '#web/lib/legal.ts';
	import { pressable } from '#web/lib/motion.ts';
	import { markdown } from '#web/lib/server/markdown.ts';
	import rules from '#web/routes/legal/content-rules.md?raw';
	import privacy from '#web/routes/legal/privacy.md?raw';
	import terms from '#web/routes/legal/terms.md?raw';
	import licence from '../../../LICENSE?raw';
	import { setup, type Setup } from './api.ts';
	import Bar from './Bar.svelte';
	// The installer for Windows. Nothing is written before the rules are accepted.

	const texts = [
		{ title: LEGAL.terms.title, html: markdown(terms) },
		{ title: LEGAL['content-rules'].title, html: markdown(rules) },
		{ title: LEGAL.privacy.title, html: markdown(privacy) },
		{ title: 'Licence (GNU AGPL 3.0)', plain: licence }
	];
	let reading = $state(false);
	let shown = $state(0);
	let text = $derived(texts[shown]!);

	let about = $state<Setup>();
	let folder = $state('');
	let accepted = $state(false);
	let desktop = $state(true);
	let step = $state<'ask' | 'work' | 'done'>('ask');
	let problem = $state('');
	$effect(() => {
		setup.about().then(
			(answer) => {
				about = answer;
				folder = answer.folder;
			},
			(cause) => (problem = String(cause))
		);
		return pressable(document.body);
	});
	async function choose() {
		folder = (await setup.folder()) ?? folder;
	}
	async function install() {
		problem = '';
		step = 'work';
		try {
			await setup.install({ folder, accepted, desktop });
			step = 'done';
		} catch (cause) {
			problem = String(cause);
			step = 'ask';
		}
	}
	const open = () => setup.open({ folder }).catch((cause) => (problem = String(cause)));
</script>

<Sky season="none" />
<Bar fixed />
<main>
	<div class="brand">
		<div class="name"><Logo /><span>ModKitsu</span></div>
		<Fox pose={step === 'done' ? 'hello' : 'carry'} />
		<p class="muted">Launcher {about?.version}</p>
	</div>
	<div class="panel stack">
		{#if step === 'ask'}
			<h1>{about?.there ? 'Update the launcher' : 'Install the launcher'}</h1>
			<form
				class="stack"
				onsubmit={(e) => {
					e.preventDefault();
					install();
				}}
			>
				<fieldset>
					<legend>The rules</legend>
					<ul>
						{#each texts as { title }, n (title)}
							<li>
								<button type="button" onclick={() => ((shown = n), (reading = true))}>
									<span>{title}</span><Icon name="right" />
								</button>
							</li>
						{/each}
					</ul>
					<label class="tick">
						<input type="checkbox" required bind:checked={accepted} />
						<span>I have read these rules and accept them.</span>
					</label>
				</fieldset>
				<div class="folder">
					<span class="muted">Installs to</span>
					<span class="path" title={folder}>{folder}</span>
					<button type="button" onclick={choose}>Change</button>
				</div>
				<label class="tick">
					<input type="checkbox" bind:checked={desktop} /><span>Put a shortcut on the desktop</span>
				</label>
				{#if problem}<p class="problem" role="alert">{problem}</p>{/if}
				<div class="answers">
					<button class="primary" disabled={!accepted || !folder}>
						<Icon name="download" />{about?.there ? 'Update' : 'Install'}
					</button>
				</div>
			</form>
		{:else if step === 'work'}
			<h1>Installing</h1>
			<p role="status">This takes a few seconds.</p>
			<progress aria-label="Installing"></progress>
		{:else}
			<h1>The launcher is ready</h1>
			<p role="status">You find it in the start menu{desktop ? ' and on the desktop' : ''}.</p>
			{#if problem}<p class="problem" role="alert">{problem}</p>{/if}
			<div class="answers">
				<button type="button" class="primary" onclick={open}>Open ModKitsu Launcher</button>
			</div>
		{/if}
	</div>
</main>

<div class="reader">
	<Dialog bind:open={reading} title={text.title}>
		{#if text.html}
			<div class="stack">
				<Notice>
					<p>
						<strong>Draft for legal review.</strong> No lawyer has checked this text yet.
					</p>
				</Notice>
				<!-- Links would leave the installer. The texts are ours and say where to look as well. -->
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
				<div
					class="prose"
					onclick={(e) => (e.target as Element).closest('a') && e.preventDefault()}
					onauxclick={(e) => e.preventDefault()}
				>
					<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized by markdown() -->
					{@html text.html}
				</div>
			</div>
		{:else}<pre>{text.plain}</pre>{/if}
	</Dialog>
</div>

<style>
	:global(:root) {
		--bar: 2.25rem;
	}
	main {
		display: grid;
		grid-template-columns: 15rem minmax(0, 1fr);
		gap: 1.5rem;
		height: calc(100dvh - var(--bar));
		padding: 0 1.5rem 1.5rem;
	}
	.brand {
		display: grid;
		grid-template-rows: auto 1fr auto;
		justify-items: center;
		align-items: end;
	}
	.name {
		display: flex;
		align-items: center;
		justify-self: start;
		gap: 0.7rem;
		font-size: 1.5rem;
		font-weight: 600;
		letter-spacing: -0.03em;
	}
	.brand > p {
		margin-top: 1rem;
		font-size: var(--small);
	}
	.panel {
		align-content: center;
		min-height: 0;
		overflow-y: auto;
		padding: 1.5rem;
		border-radius: 1.25rem;
	}
	h1 {
		font-size: 1.75rem;
	}
	form {
		gap: 0.9rem;
	}
	fieldset {
		display: grid;
		gap: 0.6rem;
		min-width: 0;
	}
	legend {
		margin-bottom: 0.5rem;
		font-weight: 600;
	}
	ul {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.5rem;
		padding: 0;
		list-style: none;
	}
	li button {
		justify-content: space-between;
		width: 100%;
		min-height: 2.6rem;
		padding-inline: 0.9rem;
		border-color: var(--line);
		border-radius: 0.7rem;
		font-weight: 400;
	}
	.tick {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		min-height: 2rem;
		cursor: pointer;
	}
	fieldset .tick {
		font-weight: 500;
	}
	.folder {
		display: flex;
		align-items: center;
		gap: 0.75rem;
	}
	.path {
		flex: 1;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	progress {
		width: 100%;
	}
	.problem {
		color: var(--bad);
	}
	.reader {
		display: contents;
		--dialog: 44rem;
	}
	pre {
		font-size: 0.8rem;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
</style>
