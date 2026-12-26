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
</script>

<Head title="Appeals" />

<section class="stack narrow">
	<h2>Open appeals</h2>
	{#if data.appeals.length}
		<p class="muted">
			A team disagrees with a decision. Read both sides, then answer. You cannot answer an appeal against your
			own decision.
		</p>
		<ul>
			{#each data.appeals as appeal (appeal.id)}
				{const failed = $derived(form?.id === appeal.id ? form : undefined)}
				{const title = $derived(appeal.title)}
				<li class="panel stack">
					<div class="row">
						<h3>{title}</h3>
						<Badge tone="bad">{appeal.decision === 'hidden' ? 'Project hidden' : 'Rejected'}</Badge>
						{#if appeal.project}
							<a
								class="button"
								href="/projects/{appeal.project.slug}{appeal.version_id
									? `/download?version=${appeal.version_id}`
									: ''}"
							>
								See what was {appeal.decision}<span class="visually-hidden"> of {title}</span>
							</a>
						{/if}
					</div>
					<dl>
						<div>
							<dt>Reason of the decision</dt>
							<dd>{appeal.decision_reason}</dd>
						</div>
						<div>
							<dt>
								Appeal by {appeal.by},
								<time datetime={appeal.created_at}>{formatDate(appeal.created_at)}</time>
							</dt>
							<dd>{appeal.reason}</dd>
						</div>
					</dl>
					<form method="POST" class="stack" {@attach enhance(submit('Appeal decided'))}>
						<input type="hidden" name="id" value={appeal.id} />
						<ReasonField label="Answer to the team" value={failed?.reason} problem={failed?.problem} />
						<Problem problem={failed?.problem} fields={['invalid_reason']} />
						<p class="muted">Accept undoes the decision. Deny keeps it for good.</p>
						<div class="row">
							<button name="decision" value="accept">
								Accept<span class="visually-hidden"> the appeal for {title}</span>
							</button>
							<button name="decision" value="deny">
								Deny<span class="visually-hidden"> the appeal for {title}</span>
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
	dl {
		display: grid;
		gap: 0.75rem;
	}
	dt {
		color: var(--ink-2);
		font-size: var(--small);
	}
	dd {
		white-space: pre-line;
	}
</style>
