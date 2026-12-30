<script lang="ts">
	import Members from '#lib/components/Members.svelte';

	let { data } = $props();
</script>

<Members
	title="People"
	lead="They have their role on every server of this node, also on those you make later."
	base="/v1/nodes/{data.node.id}/members"
	csrf={data.csrf}
	twoFactor={data.twoFactor}
	members={data.members}
	names={data.names}
/>
