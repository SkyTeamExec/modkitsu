<script lang="ts">
	import { enhance } from '$app/forms';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import type { Decision } from '#lib/server/api.ts';
	import Badge from './Badge.svelte';
	import Parts from './Parts.svelte';
	import Problem from './Problem.svelte';
	import ReasonField from './ReasonField.svelte';
	// Newest first. The page must have the action `appeal`.
	let {
		items,
		problem,
		reason
	}: { items: Decision[]; problem?: { code: string; detail: string }; reason?: string } = $props();
	// Bound, since Svelte sets a plain `open` again whenever the page reads its data anew.
	let appealing = $derived(!!problem);
	const names = {
		approved: { label: 'Approved', tone: 'ok' },
		rejected: { label: 'Rejected', tone: 'bad' },
		returned: { label: 'Changes needed', tone: 'warn' },
		hidden: { label: 'Project hidden', tone: 'bad' },
		restored: { label: 'Project restored', tone: 'ok' },
		dismissed: { label: 'Dismissed', tone: 'neutral' }
	} as const;
	const appeals = {
		open: 'You appealed. A moderator who did not make this decision will answer.',
		accepted: 'Your appeal was accepted.',
		denied: 'Your appeal was denied. This is final.'
	};
</script>

<Parts {items} name="decisions" size={10} label="Pages of decisions">
	{#snippet children(shown)}
		<ol>
			{#each shown as item (item.id)}
				<li class="panel stack">
					<div class="row">
						<Badge tone={names[item.decision].tone}>{names[item.decision].label}</Badge>
						<time class="muted" datetime={item.created_at}>{formatDate(item.created_at)}</time>
					</div>
					<p class="reason">{item.reason.replace(/^automatic: /, 'Automatic check: ')}</p>
					{#if item.appeal}
						<p>
							<strong>{appeals[item.appeal]}</strong>
							{#if item.appeal_reason}<span class="reason">{item.appeal_reason}</span>{/if}
						</p>
					{:else if item.id === items[0]!.id && (item.decision === 'rejected' || item.decision === 'hidden')}
						<details bind:open={appealing}>
							<summary class="button">Appeal this decision</summary>
							<form method="POST" action="?/appeal" class="stack" {@attach enhance(submit('Appeal sent'))}>
								<ReasonField
									label="Why is the decision wrong?"
									hint="You can appeal once. Somebody other than the person who decided will read this."
									value={reason}
									{problem}
								/>
								<input type="hidden" name="decision" value={item.id} />
								<Problem {problem} fields={['invalid_reason']} />
								<div><button>Send appeal</button></div>
							</form>
						</details>
					{/if}
				</li>
			{/each}
		</ol>
	{/snippet}
</Parts>

<style>
	ol {
		display: grid;
		gap: 0.75rem;
		padding: 0;
		list-style: none;
	}
	.reason {
		white-space: pre-line;
	}
	form {
		margin-top: 1rem;
	}
</style>
