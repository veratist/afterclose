<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { jget } from '$lib/api.js';
	import Panel from '$lib/Panel.svelte';
	import Skeleton from '$lib/Skeleton.svelte';
	import Title from '$lib/Title.svelte';
	import { viewOf } from '$lib/views.js';
	import { account, pickJob } from '$lib/account.svelte.js';

	// Same-route param changes reuse this component: stay reactive to the tab.
	let cur = $derived(viewOf(page.params.tab));

	// With an import for the selected account, hand off to its report page
	// at this tab; otherwise show the upload help card. account.sel is read
	// here, so changing the rail account re-resolves without a remount.
	let empty = $state(false);
	$effect(() => {
		const want = page.params.tab;
		const sel = account.sel;
		empty = false;
		(async () => {
			let jobs = [];
			try {
				jobs = (await jget('/api/jobs')).jobs ?? [];
			} catch {}
			if (page.params.tab !== want || account.sel !== sel) return;
			const job = pickJob(jobs);
			// Forward the URL's params (?period=) onto the report page.
			if (job) {
				const q = new URLSearchParams(page.url.searchParams);
				q.set('tab', want);
				goto(`/jobs/${job.id}?${q}`, { replaceState: true });
			} else empty = true;
		})();
	});
</script>

<Title v={cur.v} label={cur.full}>
	{#if !empty}
	<span class="selw"><span class="skel selp" aria-hidden="true"></span></span>
	{/if}
</Title>
{#if empty}
	<Panel title="No statements yet">
		<a class="slab" data-v={cur.v} href="/data">
			<span class="t">Open Your First Statement
				<span class="s">IBKR CSV → holdings, tax, trading — parsed on this machine.</span>
			</span>
			<span class="go">
				<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="17 8 12 3 7 8"></polyline><line x1="12" x2="12" y1="3" y2="15"></line></svg>
				Start
			</span>
		</a>
	</Panel>
{:else}
	<p class="sub" aria-hidden="true"><span class="skel subln"></span></p>
	<Skeleton tab={cur.tab}/>
{/if}

<style>
	.panel {
		max-width: 620px;
	}
</style>
