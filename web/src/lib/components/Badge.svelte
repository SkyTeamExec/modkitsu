<script lang="ts">
	import type { Snippet } from 'svelte';
	let { tone = 'neutral', children }: { tone?: 'neutral' | 'ok' | 'warn' | 'bad'; children: Snippet } =
		$props();
</script>

<span class={tone}>{@render children()}</span>

<style>
	span {
		display: inline-block;
		padding: 0 0.4rem;
		border: 1px solid var(--tone-line, var(--line));
		border-radius: var(--radius);
		background: var(--tone-ground, var(--ground));
		color: var(--tone-ink, var(--ink-2));
		font-size: var(--small);
		line-height: 1.5;
		white-space: nowrap;
	}
	.ok {
		--tone-line: var(--ok);
		--tone-ink: var(--ok);
	}
	.warn {
		--tone-line: var(--warn);
		--tone-ink: var(--warn);
	}
	.bad {
		--tone-line: var(--bad);
		--tone-ink: var(--bad);
	}
</style>
