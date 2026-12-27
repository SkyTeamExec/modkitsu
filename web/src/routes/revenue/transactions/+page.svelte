<script lang="ts">
	import { page } from '$app/state';
	import Earned from '#lib/components/Earned.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Head from '#lib/components/Head.svelte';
	import Icon from '#lib/components/Icon.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Transactions from '#lib/components/Transactions.svelte';
	import { monthly } from '#lib/payouts.ts';

	let { data, form } = $props();
	let months = $derived(
		monthly(data.items, { older: !!data.next, newer: page.url.searchParams.has('cursor') })
	);
	/** Newest first, as they come. */
	let years = $derived.by(() => {
		const all: { year: string; items: typeof data.items }[] = [];
		for (const item of data.items) {
			const year = item.created_at.slice(0, 4);
			if (all.at(-1)?.year === year) all.at(-1)!.items.push(item);
			else all.push({ year, items: [item] });
		}
		return all;
	});
</script>

<Head title="Transactions" />

<div class="stack">
	<header>
		<a class="button quiet" href="/revenue"><Icon name="left" />Revenue</a>
		<h1>Transactions</h1>
	</header>
	{#if months.length > 1}<Earned {months} />{/if}
	<Problem problem={form?.problem} />
	{#each years as { year, items } (year)}
		<section>
			<h2 id="year-{year}">{year}</h2>
			<Transactions {items} labelledby="year-{year}" />
		</section>
	{:else}
		<EmptyState title="Nothing earned yet">
			<p>When the revenue of a month is divided and your projects were viewed, your part appears here.</p>
		</EmptyState>
	{/each}
	<Pages next={data.next} />
</div>

<style>
	header {
		display: grid;
		justify-items: start;
		gap: 0.25rem;
	}
	header .button {
		margin-inline-start: -0.7rem;
	}
	section {
		display: grid;
		gap: 0.75rem;
	}
</style>
