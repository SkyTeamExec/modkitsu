<script lang="ts">
	import { page } from '$app/state';
	import Copy from '#lib/components/Copy.svelte';

	let origin = $derived(page.url.origin);
	let example = $derived(
		`curl "${origin}/v1/search?q=lighting&type=mod&game_version=1.21.4&loader=fabric&sort=downloads"`
	);
	const open: [string, string, string][] = [
		['GET', '/v1/search', 'Search with q, type, game_version, loader, side, sort and page'],
		['GET', '/v1/projects', 'Public projects, newest update first; sort=trending for the week'],
		['GET', '/v1/projects/{slug}', 'One project, by its address or id'],
		['GET', '/v1/projects/{id}/versions', 'Its versions with files, loaders and dependencies'],
		['GET', '/v1/versions/{id}/download', 'Sends you on to the file'],
		['POST', '/v1/files/lookup', 'Finds the versions of up to 100 files by SHA-512']
	];
	const publish: [string, string, string][] = [
		['POST', '/v1/projects/{id}/versions', 'Make a draft version (version:write)'],
		[
			'POST',
			'/v1/versions/{id}/uploads',
			'Say what file is coming; the answer holds the address to PUT it to'
		],
		['POST', '/v1/uploads/{id}/complete', 'The file has arrived: it is checked and hashed'],
		['POST', '/v1/versions/{id}/submit', 'Send the version for scanning and review']
	];
</script>

<svelte:head>
	<title>Developers | ModKitsu</title>
	<meta name="description" content="Search, download and publish on ModKitsu with its API." />
</svelte:head>

{#snippet calls(list: [string, string, string][])}
	<ul class="panel">
		{#each list as [method, path, what] (path)}
			<li><code><span>{method}</span> {path}</code>{what}</li>
		{/each}
	</ul>
{/snippet}

<div class="stack narrow">
	<h1>Developers</h1>
	<p>
		Launchers, build tools and bots can use the same API as this site. It speaks JSON. Reading needs no
		account.
	</p>
	<div class="panel example">
		<code>{example}</code>
		<Copy text={example} what="Example" />
	</div>

	<h2>Read</h2>
	{@render calls(open)}
	<p>Longer lists have a <code>next_cursor</code>: send it back as <code>cursor</code> for the next part.</p>

	<h2>Publish from a build</h2>
	<p>
		Create a token with only the permissions the build needs, keep it with the secrets of your build system
		and send it as <code>Authorization: Bearer mk_…</code>.
	</p>
	<p><a class="button primary" href="/settings/tokens">Create an API token</a></p>
	{@render calls(publish)}

	<h2>Limits and errors</h2>
	<p>
		By default one address may send 600 requests a minute, and one account 300. Above that the answer is 429
		with
		<code>Retry-After</code> in seconds. Errors carry a <code>code</code> for your program and a
		<code>detail</code> for people.
	</p>
</div>

<style>
	h2 {
		margin-top: 1rem;
	}
	.example {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
	}
	.example code {
		flex: 1 1 16rem;
		overflow-wrap: anywhere;
	}
	ul {
		padding-block: 0.25rem;
		list-style: none;
	}
	li {
		display: grid;
		gap: 0.15rem;
		padding: 0.75rem 0;
		color: var(--ink-2);
	}
	li + li {
		border-top: 1px solid var(--line);
	}
	li code {
		color: var(--ink);
		overflow-wrap: anywhere;
	}
	li span {
		color: var(--link);
		font-weight: 600;
	}
</style>
