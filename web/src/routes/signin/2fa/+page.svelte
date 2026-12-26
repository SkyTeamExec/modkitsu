<script lang="ts">
	import Head from '#lib/components/Head.svelte';
	import Field from '#lib/components/Field.svelte';

	let { form } = $props();
</script>

<Head title="Enter your code" />

<div class="stack">
	<h1>Enter your code</h1>
	<p>
		Your account has two-factor authentication. Open your authenticator app and enter the code for ModKitsu.
	</p>
	<form method="POST" class="stack">
		<Field label="Six-digit code" error={form?.error}>
			{#snippet control(attrs)}
				<input
					name="code"
					inputmode="numeric"
					autocomplete="one-time-code"
					maxlength="7"
					required
					{...attrs}
				/>
			{/snippet}
		</Field>
		<button class="primary">Continue</button>
	</form>
	<form method="POST" action="/signin?/signout"><button>Cancel and sign out</button></form>
</div>

<style>
	div.stack {
		max-width: 26rem;
	}
	input {
		font-size: 1.25rem;
		letter-spacing: 0.2em;
	}
	button {
		width: 100%;
	}
</style>
