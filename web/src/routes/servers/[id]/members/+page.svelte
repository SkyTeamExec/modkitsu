<script lang="ts">
	import Members from '#lib/components/Members.svelte';

	let { data } = $props();
</script>

<section class="stack" aria-labelledby="members">
	<h2 id="members">Members</h2>
	<Members
		base="/v1/servers/{data.server.id}/members"
		csrf={data.csrf}
		twoFactor={data.twoFactor}
		members={data.members}
		names={data.names}
		me={data.me}
	/>
</section>
