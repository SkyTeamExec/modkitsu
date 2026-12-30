<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Icon from './Icon.svelte';
	import Select from './Select.svelte';
	// Narrows a long list by what is in the address, so that a narrowed list can be sent to somebody.
	type Filter = { name: string; label: string; options: { value: string; label: string }[] };
	type Props = {
		label: string;
		filters?: Filter[];
		/** By a user name, for administrators. */
		owner?: boolean;
	};
	let { label, filters = [], owner = false }: Props = $props();
	let asked = $derived(page.url.searchParams);
	let narrowed = $derived([...asked.keys()].some((key) => key !== 'cursor'));

	function find(form: HTMLFormElement) {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- gone when this returns
		const query = new URLSearchParams();
		for (const [key, value] of new FormData(form))
			if (String(value).trim()) query.set(key, String(value).trim());
		void goto(page.url.pathname + (query.size ? `?${query}` : ''), { reset: false });
	}
</script>

{#key asked.toString()}
	<form
		role="search"
		onsubmit={(e) => (e.preventDefault(), find(e.currentTarget))}
		onchange={(e) => (e.target as Element).matches('select') && find(e.currentTarget)}
	>
		<!-- Came from a link: the servers of one node. -->
		{#if asked.get('node_id')}<input type="hidden" name="node_id" value={asked.get('node_id')} />{/if}
		<input
			class="name"
			type="search"
			name="q"
			maxlength="64"
			value={asked.get('q') ?? ''}
			aria-label={label}
			placeholder={label}
		/>
		{#if owner}
			<input
				class="owner"
				type="search"
				name="owner"
				maxlength="64"
				value={asked.get('owner') ?? ''}
				aria-label="User name of the owner"
				placeholder="Owner"
			/>
		{/if}
		{#each filters as f (f.name)}
			<div><Select name={f.name} label={f.label} value={asked.get(f.name) ?? ''} options={f.options} /></div>
		{/each}
		<button><Icon name="search" />Search</button>
		{#if narrowed}<a class="button quiet" href={page.url.pathname}><Icon name="close" />Show all</a>{/if}
	</form>
{/key}

<style>
	form {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	.name {
		flex: 1 1 14rem;
		max-width: 26rem;
	}
	.owner,
	div {
		flex: 0 1 11rem;
		min-width: 9rem;
	}
</style>
