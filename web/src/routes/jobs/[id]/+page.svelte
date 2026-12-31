<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { jview, say } from '$lib/api.js';
	import Panel from '$lib/Panel.svelte';
	import ReportGrid from '$lib/ReportGrid.svelte';
	import Skeleton from '$lib/Skeleton.svelte';
	import Table from '$lib/Table.svelte';
	import { resolveTab, viewOf } from '$lib/views.js';
	import { human } from '$lib/fmt.js';
import { mask } from '$lib/privacy.svelte.js';
import { notesOf } from '$lib/notes.js';
	import { monthsOf, hasDaily } from '$lib/period.js';
	import { backfill } from '$lib/backfill.svelte.js';
	import { captionbar } from '$lib/captionbar.svelte.js';

	// The audit page: one import job's own report; the rail's report tabs
	// (/view) render the per-account overlay instead.
	const id = page.params.id;
	let job = $state(null);
	let view = $state({});
	let err = $state('');

	// URL carries the tab so the rail can deep-link into a job's report;
	// ?period= carries the period pick (see lib/period.js).
	let tab = $derived(tabFromUrl());
	function tabFromUrl() {
		const t = resolveTab(page.url.searchParams.get('tab'));
		return viewOf(t) ? t : 'summary';
	}
	let period = $derived(page.url.searchParams.get('period') ?? '');
	let months = $derived(monthsOf(view));
	let daily = $derived(hasDaily(view));
	function setPeriod(p) {
		goto(`/jobs/${id}?tab=${tab}${p ? '&period=' + p : ''}`);
	}

	$effect(() => {
		backfill.gen; // a completed background re-parse swaps this report
		(async () => {
			try {
				const rep = await jview(id);
				job = rep.job;
				view = rep.view;
			} catch (e) {
				console.error(e);
				err = say(e);
			}
		})();
	});

	// The Data tab stays page-local: it audits THIS job's files and meta.
	const t = (name) => view[name] ?? {};
	const notes = (name, pick = [], drop = []) => notesOf(view, name, pick, drop);

	// Publish the job's period select to the layout's caption bar.
	$effect(() => {
		const p = { months, daily, period, loaded: !!job, pending: !err, onpick: setPeriod };
		captionbar.period = p;
		return () => { if (captionbar.period?.onpick === setPeriod) captionbar.period = null; };
	});
</script>

{#if err}<p class="err">{err}</p>{/if}
{#if job}
	<p class="sub">audit · job #{job.job.id}{job.job.source === 'flex' ? ' · Flex pull' : ''}{job.job.sk_version ? ' · statementkit ' + job.job.sk_version : ''}</p>
	{#if period === 'day'}
		<p class="note">monthly files only — no daily breakdown.</p>
	{/if}

	{#if tab === 'data'}
		<div class="grid g2">
			<Panel title="Files" klass="span">
				<div class="tbody">
					<table>
						<thead><tr><th>Name</th><th>Kind</th><th>Period</th><th class="r">Bytes</th></tr></thead>
						<tbody>
							{#each job.files as f}
								<tr><td>{mask(f.name)}</td><td>{f.kind}</td><td>{f.period_start}…{f.period_end}</td><td class="r">{f.bytes.toLocaleString()}</td></tr>
							{/each}
						</tbody>
					</table>
				</div>
			</Panel>
			<Panel title="Ticker map" notes={notes('ticker-map')}>
				<Table
					rows={Object.entries(t('ticker-map').sections ?? {}).map(([s, v]) => ({ section: s, ...v }))}
					cols={[{ k: 'section', label: 'Section', right: false }]}
				/>
			</Panel>
		</div>
		<Panel title="Family" klass="span" notes={notes('family')}>
			<Table
				rows={(t('family').families ?? []).map((f) => ({ ...f, members: (f.members ?? []).join(' ') }))}
				cols={[
					{ k: 'account', right: false },
					{ k: 'marker', right: false },
					{ k: 'account_type', right: false },
					{ k: 'capabilities', right: false },
					{ k: 'master_name', right: false },
					{ k: 'members', right: false },
					{ k: 'legs' },
					{ k: 'files' },
					{ k: 'nav_files' },
					{ k: 'combined_nav_files' },
					{ k: 'combine_reason', right: false }
				]}
			/>
		</Panel>
	{:else}
		<ReportGrid {tab} {period} frag={view} seriesAccount={job.job.account_id} jobID={job.job.id} strict={true}/>
	{/if}

	<details class="prov">
		<summary>Provenance</summary>
		<p>
			{job.job.targets.length} targets · status {job.job.status}
			{#if job.job.created_at}· parsed {human(job.job.created_at)}{/if} ·
			report JSON is statementkit output, stored verbatim with exact decimals; the numbers on
			screen are display-rounded.
		</p>
	</details>
{:else if !err}
	<p class="sub" aria-hidden="true"><span class="skel subln"></span></p>
	<Skeleton tab={tab}/>
{/if}
