<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { jget } from '$lib/api.js';
	import Panel from '$lib/Panel.svelte';
	import Table from '$lib/Table.svelte';
	import Title from '$lib/Title.svelte';
	import { viewOf } from '$lib/views.js';
	import { money, cell } from '$lib/fmt.js';

	const id = page.params.id;
	let job = $state(null);
	let view = $state({});
	let err = $state('');

	const tabs = [
		['summary', 'Summary'], ['holdings', 'Holdings'], ['perf', 'Performance'],
		['income', 'Income'], ['costs', 'Costs'], ['tax', 'Tax'],
		['trading', 'Trading'], ['data', 'Data']
	];

	// URL carries the tab so the rail can deep-link into a job's report.
	let tab = $derived(tabFromUrl());
	let cur = $derived(viewOf(tab));
	function tabFromUrl() {
		const t = page.url.searchParams.get('tab');
		return tabs.some(([k]) => k === t) ? t : 'summary';
	}
	function pick(k) {
		goto(`?tab=${k}`, { keepfocus: true, noscroll: true, replaceState: true });
	}

	$effect(() => {
		(async () => {
			try {
				job = await jget(`/api/jobs/${id}`);
				view = await jget(`/api/jobs/${id}/view`);
			} catch (e) {
				err = String(e.message ?? e);
			}
		})();
	});

	const t = (name) => view[name] ?? {};
	const last = (arr) => (Array.isArray(arr) && arr.length ? arr[arr.length - 1] : null);
	const recs = (name, key = 'records') => t(name)[key] ?? [];

	// stats renders label/value pairs as raised tiles.
	function stats(pairs) {
		return pairs.filter((p) => p[1] != null);
	}
</script>

{#if err}<p class="err">{err}</p>{/if}
{#if job}
	<Title v={cur.v} label={cur.full}>
		<div class="tabs">
			{#each tabs as [k, label]}
				<button class={tab === k ? 'on' : ''} onclick={() => pick(k)}>{label}</button>
			{/each}
		</div>
	</Title>
	<p class="sub">{job.job.account_id} · import #{job.job.id}</p>

	{#if tab === 'summary'}
		{@const nav = last(recs('nav-series'))}
		{@const attr = last(recs('attribution'))}
		<div class="grid g3">
			<Panel title="Net assets" src="nav-series">
				<div class="big">{nav?.closing_nav != null ? money(nav.closing_nav) : '—'}</div>
				<div class="sub">{nav?.period ?? 'no NAV record in this set'}</div>
				<div class="sub">NAV identity exact: {nav?.identity_exact ? 'yes' : 'no'}</div>
			</Panel>
			<Panel title="P&L attribution" src="attribution">
				<Table
					rows={attr ? [...Object.entries(attr.buckets ?? {}).map(([k, v]) => ({ bucket: k, usd: v })), { bucket: 'Residual', usd: attr.residual }] : []}
					cols={[{ k: 'bucket', label: 'Bucket', right: false }, { k: 'usd', label: 'USD' }]}
				/>
			</Panel>
			<Panel title="Checks" src="quality">
				<Table rows={t('quality').checks ?? []} cols={[{ k: 'check', label: 'Check', right: false }, { k: 'passed', label: 'Passed' }, { k: 'failed', label: 'Failed' }]} />
			</Panel>
		</div>
		<Panel title="Period returns" src="twr">
			<Table rows={recs('twr')} max={13} />
		</Panel>
	{:else if tab === 'holdings'}
		{@const lev = last(t('leverage').snapshots ?? [])}
		{@const cov = last(t('cash-coverage').periods ?? [])}
		<div class="grid g3">
			<Panel title="Leverage" src="leverage">
				<div class="grid g2">
					{#each stats([['Gross/NAV', lev?.gross_over_nav], ['Net/NAV', lev?.net_over_nav], ['Cash', lev?.cash_total], ['NAV', lev?.nav]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Cash coverage" src="cash-coverage">
				<Table rows={t('cash-coverage').periods ?? []} max={13} />
			</Panel>
			<Panel title="FX exposure" src="fx-exposure">
				<Table rows={t('fx-exposure').months ?? []} max={13} />
			</Panel>
		</div>
		<Panel title="Position weights" src="weights">
			<Table rows={t('weights').snapshots ?? []} max={13} />
		</Panel>
		<Panel title="Symbol P&L" src="symbol-pnl">
			<Table rows={t('symbol-pnl').symbols ?? []} max={25} />
		</Panel>
	{:else if tab === 'perf'}
		{@const chain = t('twr').chain}
		{@const x = last(recs('xirr'))}
		<div class="grid g3">
			<Panel title="Chain" src="twr">
				<div class="grid g2">
					{#each stats([['Cumulative', chain?.cumulative_return], ['Annualized', chain?.return_annualized], ['Periods', chain?.periods], ['Years', chain?.years]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Money-weighted" src="xirr">
				<div class="grid g2">
					{#each stats([['XIRR ann.', x?.xirr_annualized], ['P&L', x?.pnl], ['Flows net', x?.flows_net], ['TWR approx', x?.twr_approx]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Risk ratios" src="risk-ratios (rf)">
				{@const r = last(t('risk-ratios').series ?? [])}
				<div class="grid g2">
					{#each stats(Object.entries(r ?? {})).slice(0, 4) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
		</div>
		<Panel title="Risk series" src="risk-series">
			<Table rows={t('risk-series').series ?? []} max={13} />
		</Panel>
		<Panel title="Tail risk" src="tail-risk">
			<Table rows={t('tail-risk').series ?? []} max={13} />
		</Panel>
		<Panel title="Economics" src="economics">
			<Table rows={recs('economics')} />
		</Panel>
	{:else if tab === 'income'}
		{@const dv = t('dividends')}
		{@const it = t('interest')}
		{@const ic = t('idle-cash')}
		<div class="grid g3">
			<Panel title="Dividends" src="dividends">
				<div class="big">{money(dv.trailing_12m?.net)}</div>
				<div class="sub">trailing {dv.trailing_12m?.months ?? 0} months net</div>
				<Table rows={dv.net_by_pay_month ?? []} max={14} />
			</Panel>
			<Panel title="Interest" src="interest">
				<div class="grid g2">
					{#each stats([['Received', it.received_usd], ['Paid', it.paid_usd], ['Net', it.net], ['Rows', it.rows]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Idle cash" src="idle-cash">
				<div class="grid g2">
					{#each stats([['Min', ic.sweep_posted_rate?.min], ['Median', ic.sweep_posted_rate?.median], ['Max', ic.sweep_posted_rate?.max], ['Banks', (ic.sweep_posted_rate?.banks ?? []).join(' ')]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
		</div>
		<Panel title="Income by account-year" src="income">
			<Table rows={recs('income', 'account_years')} />
		</Panel>
		<Panel title="Dividend symbols" src="dividends">
			<Table rows={dv.symbols ?? []} />
		</Panel>
	{:else if tab === 'costs'}
		{@const bf = t('borrow-fees')}
		<div class="grid g2">
			<Panel title="Borrow fees" src="borrow-fees">
				<div class="grid g2">
					{#each stats([['Fee', bf.total?.fee], ['Symbol-days', bf.total?.symbol_days], ['Symbols', bf.total?.symbols], ['Blocks', bf.blocks]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
				<Table rows={bf.symbols ?? []} />
			</Panel>
			<Panel title="Financing legs" src="financing-legs">
				<Table rows={t('financing-legs').legs ?? []} />
			</Panel>
		</div>
		<Panel title="Cost lines by account-year" src="income">
			<Table rows={recs('income', 'account_years')} />
		</Panel>
	{:else if tab === 'tax'}
		<div class="grid g2">
			<Panel title="Wash sales" src="wash-sales">
				<Table rows={t('wash-sales').symbols ?? []} />
			</Panel>
			<Panel title="Basis reconciliation" src="basis-recon">
				<Table rows={t('basis-recon').symbols ?? []} />
			</Panel>
		</div>
		<Panel title="Realized short/long term" src="realized-stlt">
			<Table rows={recs('realized-stlt', 'account_years')} />
		</Panel>
	{:else if tab === 'trading'}
		{@const tr = t('trades')}
		<div class="grid g3">
			<Panel title="Fill structure" src="trades">
				<div class="grid g2">
					{#each stats([['Fills', tr.fills], ['Blocks', tr.blocks], ['Transfers', tr.transfers], ['Closes matched', tr.closes_matched]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Holding time" src="trades">
				<div class="grid g2">
					{#each stats([['p25', tr.hold_seconds?.p25], ['p50', tr.hold_seconds?.p50], ['p75', tr.hold_seconds?.p75], ['p90', tr.hold_seconds?.p90]]) as [label, v]}
						<div><span class="sub">{label} s</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Flow timing" src="flow-timing">
				<Table rows={t('flow-timing').events ?? []} max={13} />
			</Panel>
		</div>
		<Panel title="Fills by hour" src="trades">
			<Table rows={tr.hours ?? []} max={30} />
		</Panel>
		<Panel title="Futures roll cost" src="roll-yield">
			<Table rows={t('roll-yield').rolls ?? []} />
		</Panel>
	{:else if tab === 'data'}
		<div class="grid g2">
			<Panel title="Files" src="import">
				<table>
					<thead><tr><th class="r" right={false}>Name</th><th>Kind</th><th>Period</th><th>Bytes</th></tr></thead>
					<tbody>
						{#each job.files as f}
							<tr><td>{f.name}</td><td>{f.kind}</td><td>{f.period_start}…{f.period_end}</td><td>{f.bytes.toLocaleString()}</td></tr>
						{/each}
					</tbody>
				</table>
			</Panel>
			<Panel title="Ticker map" src="ticker-map">
				<Table
					rows={Object.entries(t('ticker-map').sections ?? {}).map(([s, v]) => ({ section: s, ...v }))}
					cols={[{ k: 'section', label: 'Section', right: false }]}
				/>
			</Panel>
		</div>
		<Panel title="Family stated" src="family-stated">
			<Table rows={t('family-stated').families ?? []} />
		</Panel>
	{/if}

	<footer class="sub">
		targets: {job.job.targets.length} · status: {job.job.status} ·
		report JSON is statementkit output, verbatim
	</footer>
{/if}

<style>
	.tabs {
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
	}
	.tabs button {
		background: var(--panel);
		color: var(--text-2);
		border: 1px solid var(--edge);
		border-radius: 8px;
		padding: 6px 14px;
		cursor: pointer;
	}
	.tabs button.on {
		background: var(--raise);
		color: var(--text-1);
	}
	.err {
		color: var(--bad);
	}
	.grid {
		display: grid;
		gap: 14px;
		margin-bottom: 14px;
	}
	.g2 {
		grid-template-columns: repeat(auto-fit, minmax(330px, 1fr));
	}
	.g3 {
		grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
	}
	footer {
		margin-top: 22px;
	}
</style>
