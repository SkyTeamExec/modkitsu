<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { read, type Level } from '#lib/console.ts';
	import { send } from '#lib/fleet.ts';
	import { tail } from '#lib/log.ts';

	let { data } = $props();
	const KEPT = 1000;
	let id = $derived(data.server.id);
	let may = $derived(new Set(data.server.permissions ?? []));
	type Line = { n: number; text: string; level: Level; tag: number };
	let lines = $state.raw<Line[]>([]);
	let link = $state<'connecting' | 'live' | 'gone'>('connecting');
	let following = $state(true);
	let command = $state('');
	let attempt = $state(0);
	let count = 0;
	let box = $state() as HTMLDivElement;

	const bottom = () => box.scrollTo({ top: box.scrollHeight });

	$effect(() => {
		void attempt;
		if (!may.has('console.read')) return;
		const source = new EventSource(`/v1/servers/${id}/console`);
		let pending: Line[] = [];
		let level: Level = '';
		let frame = 0;
		let fresh = true;
		link = 'connecting';
		source.onopen = () => {
			// Every connection starts with the latest lines again.
			fresh = true;
			link = 'live';
		};
		source.onmessage = (e) => {
			const seen = read(e.data, level);
			level = seen.level;
			pending.push({ n: ++count, text: e.data, ...seen });
			frame ||= requestAnimationFrame(async () => {
				frame = 0;
				lines = (fresh ? pending : [...untrack(() => lines), ...pending]).slice(-KEPT);
				fresh = false;
				pending = [];
				await tick();
				if (following) bottom();
			});
		};
		// A closed source does not try again: the node is away or access ended.
		source.onerror = () => (link = source.readyState === EventSource.CLOSED ? 'gone' : 'connecting');
		return () => {
			source.close();
			cancelAnimationFrame(frame);
		};
	});

	async function run(e: SubmitEvent) {
		e.preventDefault();
		if (!command.trim()) return;
		const line = command;
		command = '';
		const answer = await send(data.csrf, 'POST', `/v1/servers/${id}/console`, { line });
		if (!answer.ok) command = line;
	}
</script>

{#if may.has('console.read')}
	<section class="stack" aria-labelledby="console">
		<div class="row">
			<h2 id="console">Console</h2>
			<p class="muted" role="status">
				{link === 'live' ? 'Live' : link === 'gone' ? 'Not connected' : 'Connecting…'}
			</p>
			{#if link === 'gone'}<button onclick={() => attempt++}>Try again</button>{/if}
			{#if lines.length}
				<!-- Opens as a draft, so that nothing is shared that was not looked at. -->
				<form class="share" method="POST" action="/logs/new?/draft" enctype="multipart/form-data">
					<input type="hidden" name="title" value={data.server.name.slice(0, 100)} />
					<input type="hidden" name="text" value={tail(lines.map((l) => l.text).join('\n'))} />
					<button>Share as a log</button>
				</form>
			{/if}
		</div>
		<div class="screen">
			<!-- Not announced line by line: a busy server would never let a screen reader finish. -->
			<!-- It scrolls, so the keyboard must reach it. -->
			<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
			<div
				class="lines"
				role="log"
				aria-live="off"
				aria-label="Output of the server"
				tabindex="0"
				bind:this={box}
				onscroll={() => (following = box.scrollHeight - box.scrollTop - box.clientHeight < 40)}
			>
				{#each lines as { n, text, level, tag } (n)}<div class={level}>
						<b>{text.slice(0, tag)}</b>{text.slice(tag)}
					</div>{:else}<p>Nothing written yet.</p>{/each}
			</div>
			{#if !following}
				<button class="latest" onclick={() => ((following = true), bottom())}>Jump to latest</button>
			{/if}
		</div>
		{#if may.has('console.command')}
			<form class="row" onsubmit={run}>
				<input
					aria-label="Command"
					placeholder={data.server.status === 'running'
						? 'Type a command, for example: say hello'
						: 'Start the server to type commands'}
					maxlength="1000"
					autocomplete="off"
					spellcheck="false"
					disabled={data.server.status !== 'running'}
					bind:value={command}
				/>
				<button class="primary" disabled={data.server.status !== 'running'}>Send</button>
			</form>
		{/if}
	</section>
{:else}
	<p class="muted">Your role does not allow reading the console.</p>
{/if}

<style>
	section {
		gap: 0.75rem;
	}
	h2 {
		font-size: 1.125rem;
	}
	.screen {
		position: relative;
	}
	.lines {
		height: clamp(16rem, 100dvh - 32rem, 40rem);
		overflow: auto;
		padding: 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: var(--small);
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	/* The level stands in the line as well, so nothing is said by colour alone. */
	b {
		font-weight: inherit;
	}
	.info b {
		color: var(--ok);
	}
	.debug {
		color: var(--ink-2);
	}
	.warn,
	.error {
		margin-inline: -0.75rem;
		padding-inline: 0.75rem;
	}
	.warn {
		background: color-mix(in oklab, var(--warn) 9%, transparent);
		color: var(--warn);
	}
	.error {
		background: color-mix(in oklab, var(--bad) 11%, transparent);
		color: var(--bad);
	}
	.latest {
		position: absolute;
		inset-inline: 0;
		bottom: 0.75rem;
		width: max-content;
		margin-inline: auto;
		border-radius: 99px;
		box-shadow: var(--shadow);
	}
	.share {
		margin-inline-start: auto;
	}
	form input {
		flex: 1;
		min-width: 0;
	}
</style>
