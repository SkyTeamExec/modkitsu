<script lang="ts">
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Notice from '#lib/components/Notice.svelte';
	import Pager from '#lib/components/Pager.svelte';
	import Ranking from '#lib/components/Ranking.svelte';
	import Types from '#lib/components/Types.svelte';
	import { TYPES, type ProjectType } from '#lib/content.ts';
	import { glide } from '#lib/motion.ts';

	let { data } = $props();
	let what = $derived(data.type ? TYPES[data.type as ProjectType].many.toLowerCase() : 'projects');
	const slide = glide();
	const link = (change: Record<string, string>) => {
		const now = { period: data.all ? 'all' : '', type: data.type, ...change };
		const pairs = Object.entries(now).filter(([, value]) => value);
		return pairs.length ? `/charts?${new URLSearchParams(pairs)}` : '/charts';
	};
</script>

<svelte:head>
	<title>Charts | ModKitsu</title>
	<meta
		name="description"
		content="The most downloaded mods, plugins and packs on ModKitsu, this week and of all time."
	/>
</svelte:head>

<div class="stack">
	<div class="row head">
		<div>
			<h1>Charts</h1>
			<p>
				{data.all
					? `The most downloaded ${what} of all time.`
					: `The most downloaded ${what} of the last seven days. The list changes every day.`}
			</p>
		</div>
		<nav aria-label="Period">
			{#each [['', 'This week'], ['all', 'All time']] as [period, label] (period)}
				{const on = $derived(data.all === !!period)}
				<a
					href={link({ period: period! })}
					aria-current={on ? 'true' : undefined}
					data-sveltekit-reset="false"
				>
					{#if on}<span {@attach slide}></span>{/if}{label}
				</a>
			{/each}
		</nav>
	</div>
	<Types type={data.type} href={(type) => link({ type })} />
	<h2 class="visually-hidden">Ranking</h2>
	{#if data.items === null}
		<Notice><p>The charts cannot be loaded right now. Try again in a few minutes.</p></Notice>
	{:else if data.items.length}
		<Ranking items={data.items} from={data.from} week={!data.all} wide />
	{:else}
		<EmptyState title="Nothing here yet">
			<p>
				{data.all ? 'No such project has been published yet.' : 'Nobody downloaded any of these this week.'}
			</p>
			<a class="button" href="/search{data.type && `?type=${data.type}`}">Explore {what}</a>
		</EmptyState>
	{/if}
	{#if data.last > 1}
		<Pager current={data.page} last={data.last} href={(n) => link(n > 1 ? { page: String(n) } : {})} />
	{/if}
</div>

<style>
	.head {
		align-items: end;
		justify-content: space-between;
	}
	nav {
		display: flex;
		padding: 0.25rem;
		border: 1px solid var(--line);
		border-radius: 0.9rem;
		background: var(--surface);
	}
	nav a {
		position: relative;
		isolation: isolate;
		display: grid;
		place-items: center;
		min-height: 2.5rem;
		padding: 0 1rem;
		color: inherit;
		text-decoration: none;
	}
	nav [aria-current] {
		color: var(--on-accent);
		font-weight: 500;
	}
	span {
		position: absolute;
		z-index: -1;
		inset: 0;
		border-radius: 0.65rem;
		background: var(--accent);
		transform-origin: 0 0;
	}
</style>
