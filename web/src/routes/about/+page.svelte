<script lang="ts">
	import Crew, { gather } from '#lib/components/story/Crew.svelte';
	import Intro from '#lib/components/story/Intro.svelte';
	import Rail from '#lib/components/story/Rail.svelte';

	const steps: [string, string][] = [
		[
			'It arrives in quarantine',
			'An uploaded file goes to a separate store that nobody can download from. We take its SHA-512 fingerprint and compare it with files that were blocked before.'
		],
		[
			'It is scanned',
			'We check that the archive is what it claims to be, run a virus scanner and our own rules, and read the code for things like starting other programs, fetching code or taking sign-ins. The file is never run.'
		],
		[
			'A person looks when it matters',
			'A moderator reviews everything the scan finds suspicious, and the first three versions of every new creator.'
		],
		[
			'It is published, and stays as it is',
			'A published file cannot be replaced, only followed by a new version. Its fingerprint is on the download page, so you can check what you got.'
		],
		[
			'We can still change our mind',
			'Files are scanned again when our rules change. If a published one turns out to be malicious, its download stops and everybody who downloaded it while signed in is told.'
		]
	];
</script>

<svelte:head>
	<title>About | ModKitsu</title>
	<meta
		name="description"
		content="What ModKitsu is, what happens to a file before you can download it, and what we do not do."
	/>
</svelte:head>

<div class="page">
	<Intro title="A place for mods that shows its work" build={gather}>
		<p>
			ModKitsu is where players, server owners and creators find and publish mods, plugins, modpacks, resource
			packs and data packs for Minecraft: Java Edition.
		</p>
		<p>
			The platform is free software under the GNU Affero General Public License, version 3. The projects on it
			belong to the people who made them, each under the license its creator chose.
		</p>
		{#snippet art()}<Crew />{/snippet}
	</Intro>

	<section class="stack">
		<h2>What happens to a file</h2>
		<Rail {steps} />
		<p class="narrow">
			A file that passes is marked “No known threats found”. No scan can prove that a file is safe, so we do
			not say that it is.
		</p>
		<p><a class="button" href="/legal/content-rules">Read the content rules</a></p>
	</section>

	<section class="stack narrow">
		<h2>What we do not do</h2>
		<ul>
			<li>We do not sell mods, and downloading needs no account.</li>
			<li>We do not host game servers.</li>
			<li>We do not set advertising or tracking cookies. No ads run on ModKitsu today.</li>
			<li>We do not speak for Mojang or Microsoft: ModKitsu is not an official Minecraft product.</li>
		</ul>
		<p><a class="button primary" href="/search">Explore mods</a></p>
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
	ul {
		display: grid;
		gap: 0.6rem;
		padding-inline-start: 1.2rem;
	}
</style>
