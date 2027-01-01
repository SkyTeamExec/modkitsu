<script lang="ts">
	import { enhance } from '$app/forms';
	import type { paths } from '#lib/api/schema.d.ts';
	import { formatDate, formatMoney } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';
	import { METHODS } from '#lib/payouts.ts';
	import Badge from './Badge.svelte';
	import Icon from './Icon.svelte';
	type Entry =
		paths['/v1/me/revenue']['get']['responses'][200]['content']['application/json']['items'][number];
	// The page needs the action "cancel".
	let { items, labelledby }: { items: Entry[]; labelledby: string } = $props();
	const monthName = new Intl.DateTimeFormat('en-GB', { month: 'long', year: 'numeric', timeZone: 'UTC' });
	const named = (period: string) => monthName.format(new Date(`${period}-01T00:00:00Z`));
	const states = {
		requested: { label: 'Being sent', tone: 'warn' },
		paid: { label: 'Sent', tone: 'ok' },
		rejected: { label: 'Not sent', tone: 'bad' },
		cancelled: { label: 'Cancelled', tone: 'neutral' }
	} as const;
	function title(e: Entry) {
		if (e.kind === 'payout') return `Withdrawal by ${METHODS[e.method!].name}`;
		if (e.payout_id) return 'Withdrawal returned';
		return `${e.kind === 'reversal' ? 'Correction' : 'Ad revenue'} for ${named(e.period)}`;
	}
</script>

<ul class="panel" aria-labelledby={labelledby}>
	{#each items as e (e.id)}
		<li>
			<span class={['mark', e.amount_micros > 0 && 'in']}>
				<Icon name={e.amount_micros > 0 ? 'plus' : 'upload'} />
			</span>
			<div>
				<p class="row">
					<strong>{title(e)}</strong>
					{#if e.kind === 'payout'}
						<Badge tone={states[e.status!].tone}>{states[e.status!].label}</Badge>
					{/if}
				</p>
				{#if e.kind === 'payout' && (e.destination_hint || e.fee_micros)}
					<p class="muted">
						{[
							e.destination_hint && `To ${e.destination_hint}`,
							e.fee_micros && `${formatMoney(e.fee_micros)} of it the fee`
						]
							.filter(Boolean)
							.join(', ')}
					</p>
				{/if}
				{#if e.kind === 'payout' && e.note}
					<p class="note">{e.status === 'paid' ? 'Reference' : 'Reason'}: {e.note}</p>
				{/if}
			</div>
			{#if e.kind === 'payout' && e.status === 'requested'}
				<form method="POST" action="?/cancel" {@attach enhance(submit('Withdrawal cancelled'))}>
					<input type="hidden" name="id" value={e.payout_id} />
					<button
						class="danger"
						data-confirm="Cancel this withdrawal of {formatMoney(
							-e.amount_micros
						)}? The money goes back to your balance."
						data-action="Cancel withdrawal"
					>
						Cancel<span class="visually-hidden"> withdrawal of {formatMoney(-e.amount_micros)}</span>
					</button>
				</form>
			{/if}
			<p class="end">
				<time class="muted" datetime={e.created_at}>{formatDate(e.created_at)}</time>
				<span class={['sum', e.amount_micros > 0 && 'in']}>
					{e.amount_micros > 0 ? '+' : ''}{formatMoney(e.amount_micros)}
				</span>
			</p>
		</li>
	{/each}
</ul>

<style>
	ul {
		padding: 0.25rem 1.25rem;
		list-style: none;
	}
	li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem 0.9rem;
		padding: 0.8rem 0;
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	div {
		flex: 1 1 10rem;
		min-width: 0;
	}
	.row {
		gap: 0.25rem 0.6rem;
	}
	strong,
	.sum {
		font-weight: 500;
	}
	.muted,
	.note {
		font-size: var(--small);
	}
	.note {
		overflow-wrap: anywhere;
	}
	.mark {
		display: grid;
		place-items: center;
		width: 2.25rem;
		height: 2.25rem;
		border: 1px solid var(--line);
		border-radius: 50%;
		color: var(--ink-2);
	}
	.end {
		display: flex;
		flex-direction: column-reverse;
		align-items: end;
		margin-inline-start: auto;
	}
	.sum {
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	.in {
		color: var(--ok);
	}
	@container (min-width: 44rem) {
		.end {
			flex-direction: row;
			align-items: center;
		}
		.end time {
			min-width: 7rem;
			text-align: end;
		}
		.sum {
			min-width: 8rem;
			font-size: 1.0625rem;
			text-align: end;
		}
	}
</style>
