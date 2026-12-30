<script lang="ts">
	import Members from '#lib/components/Members.svelte';

	let { data } = $props();
</script>

<Members
	title="Members"
	lead="Who may do something with this server."
	base="/v1/servers/{data.server.id}/members"
	csrf={data.csrf}
	twoFactor={data.twoFactor}
	members={data.members}
	names={data.names}
	me={data.me}
/>
