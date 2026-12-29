<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import Fox from '#lib/components/Fox.svelte';
	import Land from '#lib/components/Land.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import Select from '#lib/components/Select.svelte';
	import { submit } from '#lib/form.ts';
	import { dayName, MONTHS, SEASONS, type Season } from '#lib/season.ts';

	let { data, form } = $props();
	const seasons = Object.entries(SEASONS) as [Exclude<Season, 'none'>, (typeof SEASONS)['snow']][];
	let scheduled = $derived(data.plan.scheduled);
	const months = [
		{ value: '', label: 'Never' },
		...MONTHS.map((label, n) => ({ value: String(n + 1).padStart(2, '0'), label }))
	];
	const of = (list: typeof data.plan.periods, id: string) => list.find(({ season }) => season === id);
</script>

<Head title="Seasons" />

<div class="stack">
	<header>
		<h1>Seasons</h1>
		<p>
			Dress the whole site for a season: the scenery, every panel and button, and the mascot. One can be on at
			a time. Turn it on and off yourself, or let the date do it. Visitors can stop what falls in the sidebar.
		</p>
	</header>
	<Problem problem={form?.problem} />
	<section class="panel stack" aria-labelledby="schedule">
		<div class="row head">
			<div>
				<div class="row">
					<h2 id="schedule">Schedule</h2>
					<Badge tone={scheduled ? 'ok' : 'neutral'}>{scheduled ? 'On' : 'Off'}</Badge>
				</div>
				<p class="muted">
					{#if scheduled}
						The date decides. Now: {data.plan.season === 'none'
							? 'no season'
							: SEASONS[data.plan.season].name}.
					{:else}
						You decide, with the buttons below. The dates are kept until you turn the schedule on.
					{/if}
				</p>
			</div>
			<form
				method="POST"
				action="?/schedule"
				{@attach enhance(submit(scheduled ? 'The schedule is off' : 'The schedule is on'))}
			>
				<button name="on" value={scheduled ? 'no' : 'yes'} class={{ primary: !scheduled }}>
					Turn {scheduled ? 'off' : 'on'} the schedule
				</button>
			</form>
		</div>
		<details open={!!form?.periods}>
			<summary class="button">Change the dates</summary>
			<form method="POST" action="?/dates" class="stack dates" {@attach enhance(submit('Dates saved'))}>
				{#each seasons as [id, { name }] (id)}
					{let period = $derived(of(form?.periods ?? data.plan.periods, id))}
					<fieldset>
						<legend>{name}</legend>
						{#each [['starts', 'First day'], ['ends', 'Last day']] as const as [end, label] (end)}
							<div class="day">
								<label for="{id}-{end}">{label}</label>
								<input
									id="{id}-{end}"
									name="{id}-{end}-day"
									type="number"
									min="1"
									max="31"
									value={period ? Number(period[end].slice(3)) || '' : ''}
								/>
								<Select
									name="{id}-{end}-month"
									label="{name}, month of the {label.toLowerCase()}"
									options={months}
									value={period?.[end].slice(0, 2) ?? ''}
								/>
							</div>
						{/each}
					</fieldset>
				{/each}
				<p class="muted">
					Days begin at midnight UTC. Festivals and birthdays go before Ramadan, and Ramadan goes before the
					season around it; no other periods can overlap. The Lunar New Year and Ramadan move every year, so
					set their days again each time. Between periods there is no season. A season with the month "Never"
					is left out.
				</p>
				<div><button class="primary">Save dates</button></div>
			</form>
		</details>
	</section>
	<ul>
		{#each seasons as [id, { name, about }] (id)}
			{let on = $derived(data.plan.season === id)}
			{let period = $derived(of(data.plan.periods, id))}
			<!-- In its own colours, whatever the page wears. -->
			<li class="scene" data-season={id}>
				<div class="view" aria-hidden="true"><Land season={id} /><Fox pose="hello" season={id} /></div>
				<div class="said">
					<div class="row">
						<h2>{name}</h2>
						{#if on}<Badge tone="ok">On</Badge>{/if}
					</div>
					<p class="muted">{about}</p>
					<p class="muted">
						{period ? `${dayName(period.starts)} to ${dayName(period.ends)}` : 'Not in the schedule'}
					</p>
					{#if !scheduled}<form
							method="POST"
							action="?/choose"
							{@attach enhance(submit(on ? `${name} is off` : `${name} is on`))}
						>
							<button name="season" value={on ? 'none' : id} class={{ primary: !on }}>
								{on ? 'Turn off' : 'Turn on'}<span class="visually-hidden"> {name}</span>
							</button>
						</form>{/if}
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
	.head {
		justify-content: space-between;
	}
	.head p {
		margin-top: 0.35rem;
	}
	summary {
		width: fit-content;
	}
	.dates {
		margin-top: 1.5rem;
	}
	fieldset {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 17rem), 1fr));
		gap: 0.75rem 1.5rem;
	}
	legend {
		margin-bottom: 0.5rem;
		font-size: 1rem;
	}
	.day {
		display: grid;
		grid-template-columns: 4.5rem 4.5rem minmax(0, 1fr);
		align-items: center;
		gap: 0.5rem;
	}
	.day label {
		font-size: var(--small);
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
