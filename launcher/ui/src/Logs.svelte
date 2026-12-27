<script lang="ts">
	import EmptyState from '#web/lib/components/EmptyState.svelte';
	import Icon from '#web/lib/components/Icon.svelte';
	import Select from '#web/lib/components/Select.svelte';
	import { toast } from '#web/lib/toast.svelte.ts';
	import { api, type Instance } from './api.ts';
	import { act, app } from './state.svelte.ts';
	let { instance }: { instance: Instance } = $props();
	let id = $derived(instance.id);
	let names = $state<string[]>();
	let name = $state('');
	let text = $state('');
	let box = $state<HTMLElement>();

	// Again when a game starts or ends.
	$effect(() => {
		void (id in app.games);
		act(`logs ${id}`, async () => {
			names = await api.logs({ id });
			name = names[0] ?? '';
		});
	});
	async function read() {
		if (!name) return;
		text = await api.log({ id, name }).catch(String);
		// What happened last is what one looks for.
		requestAnimationFrame(() => box?.scrollTo(0, box.scrollHeight));
	}
	$effect(() => void read());
	async function copy() {
		await navigator.clipboard.writeText(text);
		toast('Log copied');
	}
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
		<button type="button" onclick={copy}><Icon name="copy" />Copy</button>
		<button type="button" onclick={() => act('folder', () => api.openFolder({ id, folder: 'logs' }))}>
			<Icon name="folder" />Folder
		</button>
	</div>
	<!-- It scrolls, so the keyboard has to reach it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<pre class="panel" tabindex="0" aria-label={name} bind:this={box}>{text}</pre>
	<p class="muted">What the game uses to sign in is left out. Your name and folders can still be in a log.</p>
{:else if names}
	<EmptyState title="No logs yet"><p>The game writes one each time you play.</p></EmptyState>
{/if}

<style>
	.bar {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem;
	}
	.pick {
		flex: 1 1 14rem;
	}
	pre {
		height: max(16rem, 100dvh - 27rem);
		padding: 1rem;
		overflow: auto;
		font-size: 0.8125rem;
		line-height: 1.5;
		white-space: pre-wrap;
	}
</style>
