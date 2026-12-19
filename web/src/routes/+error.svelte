<script>
	import { page } from '$app/state';
	import Title from '$lib/Title.svelte';

	// Human sentence on the page, raw error in the console only.
	$effect(() => console.error(page.status, page.error?.message ?? page.error));
	const unknownView = () => /^unknown view/.test(page.error?.message ?? '');
</script>

<Title v="home" label="Not found" />
<div class="panel">
	{#if page.status === 404}
		<p>{unknownView() ? 'There is no report tab by that name.' : 'No such page on this Afterclose.'}</p>
	{:else}
		<p>Something went wrong: {page.error?.message ?? `server said ${page.status}`}.</p>
	{/if}
	<p><a href="/view/summary">Go to Summary →</a></p>
</div>

<style>
	.panel p {
		margin: 6px 0;
	}
</style>
