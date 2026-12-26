<script lang="ts">
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Fox from '#lib/components/Fox.svelte';
	import Land from '#lib/components/Land.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import { submit } from '#lib/form.ts';
	import { SEASONS, type Season } from '#lib/season.ts';

	let { data, form } = $props();
	const seasons = Object.entries(SEASONS) as [Exclude<Season, 'none'>, (typeof SEASONS)['snow']][];
</script>

<svelte:head><title>Seasons | ModKitsu</title></svelte:head>

<div class="stack">
	<header>
		<h1>Seasons</h1>
		<p>
			Dress the whole site for a season: the scenery, every panel and button, and the fox. One can be on at a
			time, by day and by night, and it stays on until you turn it off. Visitors can stop what falls in the
			sidebar.
		</p>
	</header>
	<Problem problem={form?.problem} />
	<ul>
		{#each seasons as [id, { name, about }] (id)}
			{let on = $derived(data.season === id)}
			<!-- In its own colours, whatever the page wears. -->
			<li class="scene" data-season={id}>
				<div class="view" aria-hidden="true"><Land season={id} /><Fox pose="hello" season={id} /></div>
				<div class="said">
					<div class="row">
						<h2>{name}</h2>
						{#if on}<Badge tone="ok">On</Badge>{/if}
					</div>
					<p class="muted">{about}</p>
					<form method="POST" {@attach enhance(submit(on ? `${name} is off` : `${name} is on`))}>
						<button name="season" value={on ? 'none' : id} class={{ primary: !on }}>
							{on ? 'Turn off' : 'Turn on'}<span class="visually-hidden"> {name}</span>
						</button>
					</form>
				</div>
			</li>
		{/each}
	</ul>
</div>

<style>
	header p {
		margin-top: 0.35rem;
		max-width: 44rem;
	}
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 24rem), 1fr));
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	li {
		overflow: hidden;
		border: 1px solid var(--line);
		border-radius: 1.1rem;
		background: var(--panel);
	}
	.view {
		position: relative;
		height: 11rem;
		margin-top: 8px;
		overflow: hidden;
		background: var(--ground);
	}
	.view > :global(svg:last-child) {
		position: absolute;
		right: 1rem;
		bottom: 0.25rem;
		width: 11rem;
	}
	.said {
		display: grid;
		gap: 0.6rem;
		padding: 1.1rem 1.25rem 1.25rem;
	}
	form {
		margin-top: 0.4rem;
	}
</style>
