<script lang="ts">
	import Notice from './Notice.svelte';
	import { TWO_FACTOR } from '#lib/fleet.ts';
</script>

<Notice>
	<p>{TWO_FACTOR}</p>
	<p><a href="/settings/security">Turn on two-factor authentication</a></p>
</Notice>
