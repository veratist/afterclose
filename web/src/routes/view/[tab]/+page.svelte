<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { jget } from '$lib/api.js';
	import Panel from '$lib/Panel.svelte';
	import Title from '$lib/Title.svelte';
	import { viewOf } from '$lib/views.js';

	// Same-route param changes reuse this component: stay reactive to the tab.
	let cur = $derived(viewOf(page.params.tab));

	// With any import present, hand off to its report page at this tab;
	// otherwise show the upload help card.
	let empty = $state(false);
	$effect(() => {
		const want = page.params.tab;
		(async () => {
			let jobs = [];
			try {
				jobs = (await jget('/api/jobs')).jobs ?? [];
			} catch {}
			if (page.params.tab !== want) return;
			if (jobs.length) goto(`/jobs/${jobs[0].id}?tab=${want}`, { replaceState: true });
			else empty = true;
		})();
	});
</script>

<Title v={cur.v} label={cur.full}/>
{#if empty}
	<Panel title="No statements yet" src="data needed">
		<p>
			Upload IBKR activity-statement CSVs under
			<a href="/data">Data</a>. Each import runs every analysis target,
			and this view fills in from the latest import.
		</p>
	</Panel>
{/if}

<style>
	.panel {
		max-width: 560px;
	}
</style>
