<script>
	import { jget, jsend, say, dropReport } from '$lib/api.js';
	import { human, checkSentence } from '$lib/fmt.js';
	import { account, selectAccount, refreshAccount, accountLabel } from '$lib/account.svelte.js';
import { mask } from '$lib/privacy.svelte.js';
	import { backfill } from '$lib/backfill.svelte.js';
	import Upload from '$lib/Upload.svelte';
	import Panel from '$lib/Panel.svelte';
	import Settings from '$lib/Settings.svelte';
	import Consolidated from '$lib/Consolidated.svelte';
	import FlexSettings from '$lib/FlexSettings.svelte';
	import Skel from '$lib/Skel.svelte';

	let jobs = $state([]);
	let quality = $state([]); // {id, rep} per job shipping a quality report
	let loaded = $state(false);
	let err = $state('');

	$effect(() => {
		backfill.gen; // re-parse swaps re-stamps too: keep the table honest
		reload();
	});
	async function reload() {
		try {
			jobs = (await jget('/api/jobs')).jobs ?? [];
			err = '';
		} catch (e) {
			console.error(e);
			err = say(e);
		}
		quality = (
			await Promise.allSettled(
				jobs.map((j) => jget(`/api/jobs/${j.id}/report/quality`).then((rep) => ({ id: j.id, rep })))
			)
		).filter((r) => r.status === 'fulfilled').map((r) => r.value);
		loaded = true;
	}

	// Data checks: the per-job quality reports folded over all sessions. Only
	// checks that failed print; a check that tested no rows stays out. Upstream
	// notes are documentation, not alarms, so a note shows only while the
	// problem it explains is present (prefix match; a reworded line drops out).
	const NOTE_TRIGGERS = [
		['close identity', (a) => (a.byKey.get('close_identity_rate')?.failed ?? 0) > 0],
		['open-row Realized', (a) => a.artifactJobs.length > 0]
	];
	const qc = $derived.by(() => {
		const byKey = new Map();
		const artifactJobs = [];
		const seen = new Set();
		for (const { id, rep } of quality) {
			for (const c of rep.checks ?? []) {
				const k = byKey.get(c.check) ?? { check: c.check, passed: 0, failed: 0, jobs: [] };
				k.passed += Number(c.passed);
				k.failed += Number(c.failed);
				if (Number(c.failed) > 0) k.jobs.push(id);
				byKey.set(c.check, k);
			}
			if (Number(rep.shares?.open_rows_with_realized?.marker_like ?? 0) > 0) artifactJobs.push(id);
			for (const n of rep.notes ?? []) seen.add(n);
		}
		const all = [...byKey.values()];
		return {
			failing: all.filter((c) => c.failed > 0).sort((a, b) => b.failed - a.failed),
			passed: all.filter((c) => !c.failed && c.passed).length,
			notes: [...seen]
				.filter((n) => NOTE_TRIGGERS.some(([p, f]) => n.startsWith(p) && f({ byKey, artifactJobs })))
				.map(mask)
		};
	});

	let accounts = $derived.by(() => {
		const m = new Map();
		for (const j of jobs)
			for (const id of j.accounts ?? []) m.set(id, (m.get(id) ?? 0) + 1);
		const ids = account.known.length ? account.known : [...m.keys()];
		return ids.map((id) => ({ id, count: m.get(id) ?? 0 }));
	});

	// Undo-first delete: the row drops at once and the DELETE only fires
	// when the 8s toast drains; Undo aborts the plan and refetches.
	const DRAIN_MS = 8000;
	let pending = $state(null); // {id, account_id, file_count, timer}

	function del(j) {
		clearTimeout(pending?.timer);
		jobs = jobs.filter((x) => x.id !== j.id);
		const timer = setTimeout(finish, DRAIN_MS);
		pending = { ...j, timer };
	}

	async function finish() {
		const { id } = pending;
		pending = null;
		dropReport(id);
		try {
			await jsend(`/api/jobs/${id}`, 'DELETE');
			refreshAccount();
		} catch (e) {
			console.error(e);
			err = say(e);
		}
		reload();
	}

	function undo() {
		clearTimeout(pending?.timer);
		pending = null;
		reload();
	}
</script>

<svelte:window on:keydown={(e) => pending && e.key === 'Enter' && undo()} />

<p class="sub">Two steps: drop a PortfolioAnalyst CSV for full history, then connect Flex Web Service reports to keep the record current.</p>
{#if err}<p class="err">{err}</p>{/if}

<div class="cols">
	<Panel title="New import" src="1 — backfill history">
		<Upload first={loaded && !jobs.length} />
	</Panel>
	<Panel title="Analysis settings" src="applied to every import">
		<Settings />
		<Consolidated />
	</Panel>
	<Panel title="Flex reports" src="2 — keep it current · automatic hourly pull" klass="span">
		<FlexSettings />
	</Panel>
	<Panel title="Accounts" src="parsed from statement files" klass="fit">
		{#if !loaded}
			<Skel rows={2}/>
		{:else if !accounts.length}
			<div class="sub">no accounts parsed yet</div>
		{:else}
			<table>
				<thead><tr><th>Account</th><th class="r">Jobs</th></tr></thead>
				<tbody>
					{#each accounts as a}
						<tr><td><a href="/view/summary" onclick={() => selectAccount(a.id)}>{mask(a.id)}</a>{#if accountLabel(a.id)}<span class="sub"> · {mask(accountLabel(a.id))}</span>{/if}</td><td class="r">{a.count}</td></tr>
					{/each}
				</tbody>
			</table>
		{/if}
	</Panel>
	<Panel title="Jobs" src="one parsing session each" klass="fill">
		{#if !loaded}
			<Skel rows={3}/>
		{:else if !jobs.length}
			<div class="sub">nothing parsed yet — drop CSVs on the left or wait for a Flex pull</div>
		{:else}
			<div class="tbody">
			<table>
				<thead><tr><th>ID</th><th>Source</th><th>Format</th><th>Accounts</th><th class="r">Files</th><th>Created</th><th></th></tr></thead>
				<tbody>
					{#each jobs as j}
						<tr>
							<td><a href="/jobs/{j.id}">{j.id}</a></td>
							<td>{j.source === 'flex' ? 'Flex pull' : 'Upload'}</td>
							<td>{{ portfolio: 'Portfolio', xml: 'Flex XML', csv: 'CSV' }[j.format] ?? '—'}</td>
							<td>{(j.accounts ?? []).map(mask).join(', ') || '—'}</td>
							<td class="r">{j.file_count}</td>
							<td>{human(j.created_at)}</td>
							<td>
								<button
									class="ctl danger"
									aria-label="Delete job {j.id} — {(j.accounts ?? []).map(mask).join(', ') || 'unparsed'}, {j.file_count} files"
									onclick={() => del(j)}><svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 6h18"></path><path d="M19 6v14c0 1 1 2 2 2H7c-1 0-2-1-2-2V6"></path><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"></path><line x1="10" x2="10" y1="11" y2="17"></line><line x1="14" x2="14" y1="11" y2="17"></line></svg>Delete</button>
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
			</div>
		{/if}
	</Panel>
	<Panel title="Data checks" src="identity self-tests per import" klass="span" notes={qc.notes}>
		{#if !loaded}
			<Skel rows={2}/>
		{:else if !jobs.length}
			<div class="sub">nothing parsed yet</div>
		{:else if !qc.failing.length}
			<div class="sub">All checks passed on {quality.length} import{quality.length === 1 ? '' : 's'}.</div>
		{:else}
			<ul class="checks">
				{#each qc.failing as c (c.check)}
					<li>
						<span class="flag bad">{c.failed} failed</span>
						<span>{checkSentence(c)} · jobs&thinsp;{#each c.jobs as j, i}{i ? ', ' : ''}<a href="/jobs/{j}">{j}</a>{/each}</span>
					</li>
				{/each}
				{#if qc.passed}<li class="sub">All {qc.passed} other check{qc.passed === 1 ? '' : 's'} passed.</li>{/if}
			</ul>
		{/if}
	</Panel>
</div>

{#if pending}
	<div class="toast" role="status">
		<span>Job #{pending.id} deleted.</span>
		<button class="ctl primary" onclick={undo}>Undo</button>
		<span class="drain" style="animation-duration:{DRAIN_MS}ms"></span>
	</div>
{/if}

<style>
	.cols {
		display: grid;
		grid-template-columns: minmax(300px, 460px) 1fr;
		gap: 18px;
		margin-top: 16px;
	}
	/* tall cells (Delete buttons, wrapped account lists) sit middle */
	.cols table td {
		vertical-align: middle;
	}
	.checks {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.checks li {
		display: flex;
		gap: 10px;
		align-items: baseline;
		padding: 4px 0;
	}
	/* the Jobs card's account column lists every member id — wrap it rather
	   than push the card into a sideways scroll (7px gutter, the span-column rule) */
	.cols .tbody td, .cols .tbody th {
		white-space: normal;
		padding-right: 7px;
	}
	.toast {
		position: fixed;
		left: 50%;
		bottom: 22px;
		transform: translateX(-50%);
		z-index: 9;
		display: flex;
		align-items: center;
		gap: 14px;
		background-color: var(--panel);
		border: 1px solid var(--edge);
		border-radius: 10px;
		padding: 12px 16px;
		box-shadow: 0 10px 30px -10px var(--cast);
		overflow: hidden;
	}
	.toast .drain {
		position: absolute;
		left: 0;
		bottom: 0;
		height: 3px;
		background-color: var(--bad);
		animation: drain linear forwards;
	}
	@keyframes drain {
		from {
			width: 100%;
		}
		to {
			width: 0;
		}
	}
	@media (max-width: 980px) {
		.cols {
			grid-template-columns: 1fr;
		}
	}
</style>
