<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import { enhance } from '$app/forms';
	import Badge from '#lib/components/Badge.svelte';
	import EmptyState from '#lib/components/EmptyState.svelte';
	import Pages from '#lib/components/Pages.svelte';
	import Problem from '#lib/components/Problem.svelte';
	import ReasonField from '#lib/components/ReasonField.svelte';
	import { formatDate } from '#lib/content.ts';
	import { submit } from '#lib/form.ts';

	let { data, form } = $props();
	let picked = $state<Record<string, string>>({});
</script>

<Head title="Appeals" />

<section class="stack narrow">
	<h2>Open appeals</h2>
	{#if data.appeals.length}
		<p class="muted">
			A team says a decision was wrong. Read both sides, then choose. You cannot answer an appeal against your
			own decision.
		</p>
		<ul>
			{#each data.appeals as appeal (appeal.id)}
				{const failed = $derived(form?.id === appeal.id ? form : undefined)}
				{const title = $derived(appeal.title)}
				{const hidden = $derived(appeal.decision === 'hidden')}
				{const choice = $derived(picked[appeal.id] ?? failed?.decision ?? '')}
				<li class="panel stack">
					<div class="row">
						<h3>{title}</h3>
						<Badge tone="bad">{hidden ? 'Project blocked' : 'Version rejected'}</Badge>
						{#if appeal.project}
							<a
								href="/projects/{appeal.project.slug}{appeal.version_id
									? `/download?version=${appeal.version_id}`
									: ''}"
								target="_blank"
							>
								Look at the {hidden ? 'project' : 'version'}<span class="visually-hidden">: {title}</span>
							</a>
						{/if}
					</div>
					<div class="sides">
						<div>
							<h4>Why it was {hidden ? 'blocked' : 'rejected'}</h4>
							<blockquote>{appeal.decision_reason}</blockquote>
						</div>
						<div>
							<h4>Why the team disagrees</h4>
							<blockquote>{appeal.reason}</blockquote>
							<p class="muted by">
								{appeal.by},
								<time datetime={appeal.created_at}>{formatDate(appeal.created_at)}</time>
							</p>
						</div>
					</div>
					<form method="POST" class="stack" {@attach enhance(submit('Appeal decided'))}>
						<input type="hidden" name="id" value={appeal.id} />
						<fieldset class="verdicts">
							<legend>Your decision</legend>
							<label>
								<input
									type="radio"
									name="decision"
									value="accept"
									required
									checked={choice === 'accept'}
									onchange={() => (picked[appeal.id] = 'accept')}
								/>
								<span>
									<strong>Accept: {hidden ? 'lift the block' : 'publish the version'}</strong>
									<span class="muted">
										{hidden
											? 'The project is visible again. One that was never approved goes back to review.'
											: 'Everybody can download it. In a project that is still new, it waits for that review.'}
									</span>
								</span>
							</label>
							<label>
								<input
									type="radio"
									name="decision"
									value="deny"
									required
									checked={choice === 'deny'}
									onchange={() => (picked[appeal.id] = 'deny')}
								/>
								<span>
									<strong>Deny: keep it {hidden ? 'blocked' : 'rejected'}</strong>
									<span class="muted">This is final. The decision stays as it is.</span>
								</span>
							</label>
						</fieldset>
						<ReasonField
							label="Message to the team"
							hint="Say why. The team reads this."
							value={failed?.reason}
							problem={failed?.problem}
						/>
						<Problem problem={failed?.problem} fields={['invalid_reason']} />
						<div>
							<button
								class={choice === 'deny' ? 'danger' : 'primary'}
								data-confirm={choice === 'deny' ? `Deny the appeal for ${title}? This is final.` : undefined}
								data-action="Deny the appeal"
							>
								{choice === 'accept'
									? 'Accept the appeal'
									: choice === 'deny'
										? 'Deny the appeal'
										: 'Send decision'}<span class="visually-hidden">&nbsp;for {title}</span>
							</button>
						</div>
					</form>
				</li>
			{/each}
		</ul>
	{:else}
		<EmptyState title="No open appeals">
			<p>When a team disagrees with a decision, another moderator answers here.</p>
		</EmptyState>
	{/if}
	<Pages next={data.next} />
</section>

<style>
	ul {
		display: grid;
		gap: 1rem;
		padding: 0;
		list-style: none;
	}
	h3 {
		font-size: 1rem;
		font-weight: 600;
	}
	h4 {
		color: var(--ink-2);
		font-size: var(--small);
		font-weight: 500;
	}
	.sides {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
		gap: 1rem;
	}
	blockquote {
		margin: 0.25rem 0 0;
		padding-inline-start: 0.85rem;
		border-inline-start: 3px solid var(--line-strong);
		overflow-wrap: anywhere;
		white-space: pre-line;
	}
	.by {
		margin-top: 0.25rem;
		font-size: var(--small);
	}
	legend {
		margin-bottom: 0.5rem;
		font-weight: 600;
	}
</style>
