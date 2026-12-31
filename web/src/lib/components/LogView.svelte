<script lang="ts">
	import { tick, type Snippet } from 'svelte';
	import { check, lines, plain, type Finding } from '#lib/log.ts';
	import type { Level } from '#lib/console.ts';
	import Icon from './Icon.svelte';
	// A log of the game with the colours of the console, which can be searched, filtered and checked.
	// `text` is what the game wrote; `actions` stand beside the button that checks it.
	type Fix = { label: string; run: () => void };
	let {
		text,
		name,
		actions,
		fix
	}: {
		text: string;
		name: string;
		actions?: Snippet;
		/** What can be done about a finding here, if anything. */
		fix?: (found: Finding) => Fix | undefined;
	} = $props();

	const LEVELS = [
		['error', 'Errors'],
		['warn', 'Warnings'],
		['info', 'Info']
	] as const;
	let all = $derived(lines(plain(text).replace(/\n+$/, '')));
	let counts = $derived(
		all.reduce<Partial<Record<Level, number>>>((sum, { level, tag }) => {
			// A stack trace goes with the line above it, and is no error of its own.
			if (tag) sum[level] = (sum[level] ?? 0) + 1;
			return sum;
		}, {})
	);
	let level = $state<Level>('');
	let words = $state('');
	let sought = $derived(words.trim().toLowerCase());
	let shown = $derived(level ? all.filter((l) => l.level === level) : all);
	let matches = $derived(
		sought ? shown.filter((l) => l.text.toLowerCase().includes(sought)).map((l) => l.n) : []
	);
	/** The line that one was led to. */
	let marked = $state<number>();
	let found = $state<Finding[]>();
	let box = $state<HTMLElement>()!;

	$effect(() => {
		void text;
		found = marked = undefined;
		// What happened last is what one looks for, but a crash report says first what matters.
		const top = /^\s*-{4} Minecraft Crash Report/.test(text);
		void tick().then(() => box?.scrollTo(0, top ? 0 : box.scrollHeight));
	});
	async function lead(n: number) {
		marked = n;
		await tick();
		const line = box.querySelector<HTMLElement>(`[data-n="${n}"]`);
		if (line) box.scrollTo({ top: line.offsetTop - box.clientHeight / 3 });
		// What the check found can have pushed the log out of sight.
		box.scrollIntoView({ block: 'nearest' });
	}
	/** To the next match, or the one before; around at the ends. */
	function step(by: 1 | -1) {
		if (!matches.length) return;
		const at = matches.indexOf(marked ?? -1);
		void lead(
			matches[at < 0 ? (by > 0 ? 0 : matches.length - 1) : (at + by + matches.length) % matches.length]!
		);
	}
	function show(n: number) {
		level = '';
		void lead(n);
	}
	/** The parts of a line, every second one of which is what was sought. */
	function parts(line: string): string[] {
		if (!sought) return [line];
		const out: string[] = [];
		const low = line.toLowerCase();
		let from = 0;
		for (let at; (at = low.indexOf(sought, from)) >= 0; from = at + sought.length)
			out.push(line.slice(from, at), line.slice(at, at + sought.length));
		return [...out, line.slice(from)];
	}
</script>

{#snippet marks(line: string)}{#each parts(line) as part, i (i)}{#if i % 2}<mark>
				{part}
			</mark>{:else}{part}{/if}{/each}{/snippet}

<div class="log">
	<div class="tools">
		<div class="find">
			<input
				type="search"
				bind:value={words}
				oninput={() => (marked = undefined)}
				onkeydown={(e) => {
					if (e.key !== 'Enter') return;
					e.preventDefault();
					step(e.shiftKey ? -1 : 1);
				}}
				aria-label="Search this log"
				placeholder="Search this log"
			/>
			{#if sought}
				<span class="muted" role="status">
					{matches.length
						? `${matches.includes(marked ?? -1) ? matches.indexOf(marked!) + 1 : '–'} of ${matches.length}`
						: 'Not found'}
				</span>
				<button type="button" class="quiet up" aria-label="Previous match" onclick={() => step(-1)}>
					<Icon name="down" />
				</button>
				<button type="button" class="quiet" aria-label="Next match" onclick={() => step(1)}>
					<Icon name="down" />
				</button>
			{/if}
		</div>
		<div class="picks" role="radiogroup" aria-label="Show">
			<label><input type="radio" name="level" value="" bind:group={level} />All</label>
			{#each LEVELS as [value, label] (value)}
				<label>
					<input type="radio" name="level" {value} bind:group={level} />{label}
					<span class={['count', { some: counts[value] }]} data-level={value}>{counts[value] ?? 0}</span>
				</label>
			{/each}
		</div>
		<div class="row">
			<button type="button" onclick={() => (found = check(plain(text)))}>
				<Icon name="check" />Check for problems
			</button>
			{@render actions?.()}
		</div>
	</div>
	<div role="status">
		{#if found}
			<section class="panel found" aria-label="What the check found">
				{#if found.length}
					<ul>
						{#each found as one (one.id + one.title)}
							<li>
								<strong>{one.title}</strong>
								<p>{one.help}</p>
								<code>{one.said}</code>
								{const done = $derived(fix?.(one))}
								<div class="row">
									{#if done}<button type="button" class="primary" onclick={done.run}>
											{done.label}
										</button>{/if}
									<button type="button" onclick={() => show(one.line)}>Show line {one.line}</button>
								</div>
							</li>
						{/each}
					</ul>
				{:else}
					<p>
						<strong>Nothing found.</strong> This log has none of the problems that ModKitsu knows.
						{#if counts.error}It has errors, which you can look at with “Errors”.{/if}
					</p>
				{/if}
				<button
					type="button"
					class="quiet"
					aria-label="Close what was found"
					onclick={() => (found = undefined)}
				>
					<Icon name="close" />
				</button>
			</section>
		{/if}
	</div>
	<!-- It scrolls, so the keyboard has to reach it. -->
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div class="lines" role="region" tabindex="0" aria-label={name} bind:this={box}>
		{#each shown as { n, text, level, tag } (n)}<div class={[level, { marked: n === marked }]} data-n={n}>
				<b>{@render marks(text.slice(0, tag))}</b>{@render marks(text.slice(tag))}
			</div>{:else}<p>Nothing of this kind is in the log.</p>{/each}
	</div>
</div>

<style>
	.log {
		display: grid;
		grid-template-columns: minmax(0, 1fr);
		gap: 0.75rem;
	}
	.log > [role='status']:empty {
		display: none;
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.75rem;
	}
	.find {
		position: relative;
		display: flex;
		flex: 1 1 16rem;
		align-items: center;
		gap: 0.25rem;
	}
	.find input {
		flex: 1;
		min-width: 0;
	}
	.find span {
		padding-inline: 0.35rem;
		font-size: var(--small);
		font-variant-numeric: tabular-nums;
	}
	.up :global(svg) {
		rotate: 180deg;
	}
	.picks label:not(:hover, :has(:checked)) {
		background: var(--surface);
	}
	.count {
		font-size: var(--small);
		font-variant-numeric: tabular-nums;
	}
	label:not(:has(:checked)) .some[data-level='error'] {
		color: var(--bad);
	}
	label:not(:has(:checked)) .some[data-level='warn'] {
		color: var(--warn);
	}
	.found {
		display: flex;
		align-items: start;
		justify-content: space-between;
		gap: 1rem;
		padding: 1rem;
	}
	.found ul {
		display: grid;
		flex: 1;
		gap: 1rem;
		min-width: 0;
		padding: 0;
		list-style: none;
	}
	.found li {
		display: grid;
		justify-items: start;
		gap: 0.35rem;
	}
	.found li + li {
		padding-top: 1rem;
		border-top: 1px solid var(--line);
	}
	.found code {
		max-width: 100%;
		font-size: var(--small);
		overflow-wrap: anywhere;
	}
	/* As the console of a server. */
	.lines {
		position: relative;
		max-height: max(16rem, 100dvh - 25rem);
		overflow: auto;
		padding: 0.75rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--panel);
		font-family: ui-monospace, 'Cascadia Mono', Consolas, monospace;
		font-size: var(--small);
		line-height: 1.5;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	/* An empty line is one as well. */
	.lines > div {
		min-height: 1.5em;
		margin-inline: -0.75rem;
		padding-inline: 0.75rem;
	}
	/* The level stands in the line as well, so nothing is said by colour alone. */
	b {
		font-weight: inherit;
	}
	.lines .info b {
		color: var(--ok);
	}
	.lines .debug {
		color: var(--ink-2);
	}
	.lines .warn {
		background: color-mix(in oklab, var(--warn) 9%, transparent);
		color: var(--warn);
	}
	.lines .error {
		background: color-mix(in oklab, var(--bad) 11%, transparent);
		color: var(--bad);
	}
	.lines .marked {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	mark {
		border-radius: 0.15rem;
		background: var(--accent);
		color: var(--on-accent);
	}
</style>
