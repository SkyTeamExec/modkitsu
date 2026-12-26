<script lang="ts">
	import Intro from '#lib/components/story/Intro.svelte';
	import Loading, { load } from '#lib/components/story/Loading.svelte';
	import Rail from '#lib/components/story/Rail.svelte';
	import Scene from '#lib/components/story/Scene.svelte';
	import Split, { split } from '#lib/components/story/Split.svelte';

	const steps: [string, string][] = [
		[
			'Create the project',
			'Give it a name, a summary, a license and pictures. It stays a draft that only your team can see.'
		],
		[
			'Add a version',
			'Say which Minecraft versions and loaders it is for and what it depends on, then upload the file, up to 250 MiB.'
		],
		[
			'Submit it for review',
			'The file is scanned. A moderator also reads your first three versions, and anything the scan finds suspicious.'
		],
		[
			'Make it public',
			'Once a version is published you can show the project to everybody. Followers hear about each new version.'
		]
	];
</script>

<svelte:head>
	<title>For creators | ModKitsu</title>
	<meta
		name="description"
		content="Publish mods, plugins and packs on ModKitsu: how a project goes public, how teams work and how ad revenue would be shared."
	/>
</svelte:head>

<div class="page">
	<Intro title="Publish your mods and keep your rights" build={load}>
		<p>
			Your work stays yours. You choose the license, and you let ModKitsu store, scan and distribute the files
			under it.
		</p>
		<p><a class="button primary" href="/dashboard/new">Start a project</a></p>
		{#snippet art()}<Loading />{/snippet}
	</Intro>

	<section class="stack">
		<h2>From first upload to public</h2>
		<Rail {steps} />
		<p class="narrow">
			If a version is rejected you are told why. You can appeal, and a different moderator decides on the
			appeal.
		</p>
	</section>

	<Scene title="80% of net ad revenue is for creators" build={split}>
		<p>
			Eight crates of every ten are yours. Net means what ModKitsu receives after the ad network’s cut,
			invalid traffic and refunds.
		</p>
		<p>
			It is divided by the valid page views of each project, then inside your team by the shares you set.
			Downloads are not paid, so nobody gains from faking them.
		</p>
		<p><strong>No ads run on ModKitsu today, so balances are $0 and payouts are switched off.</strong></p>
		{#snippet art()}<Split />{/snippet}
	</Scene>

	<section class="stack narrow">
		<h2>Made for teams</h2>
		<p>
			Invite others to a project and give each of them a role: some upload versions, some also edit the page,
			and owners run the team. Everybody on the team can see how many page views and downloads the project had
			per day.
		</p>
		<p>Build tools can upload for you with an API token that you can revoke at any time.</p>
		<p><a class="button primary" href="/dashboard/new">Start a project</a></p>
	</section>
</div>

<style>
	.page {
		display: grid;
		gap: clamp(3rem, 7vw, 6rem);
	}
	h2 {
		font-size: clamp(1.75rem, 1.2rem + 2vw, 2.75rem);
		letter-spacing: -0.035em;
	}
	strong {
		font-weight: 600;
	}
</style>
