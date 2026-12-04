<script>
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { jget } from '$lib/api.js';
	import Panel from '$lib/Panel.svelte';
	import Table from '$lib/Table.svelte';
	import Title from '$lib/Title.svelte';
	import { viewOf } from '$lib/views.js';
	import { money, cell } from '$lib/fmt.js';
	import { monthsOf, windowOf, per } from '$lib/period.js';

	const id = page.params.id;
	let job = $state(null);
	let view = $state({});
	let err = $state('');

	// URL carries the tab so the rail can deep-link into a job's report;
	// ?period= carries the period pick (see lib/period.js).
	let tab = $derived(tabFromUrl());
	let cur = $derived(viewOf(tab));
	function tabFromUrl() {
		const t = page.url.searchParams.get('tab');
		return viewOf(t) ? t : 'summary';
	}
	let period = $derived(page.url.searchParams.get('period') ?? '');
	let months = $derived(monthsOf(view));
	let w = $derived(windowOf(period, months));
	let monthGroups = $derived(
		[...new Set(months.map((m) => m.slice(0, 4)))].map((y) => [
			y,
			months.filter((m) => m.startsWith(y))
		])
	);
	function setPeriod(p) {
		goto(`/jobs/${id}?tab=${tab}${p ? '&period=' + p : ''}`);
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
	const notes = (name) => t(name).notes ?? [];
	const last = (arr) => (Array.isArray(arr) && arr.length ? arr[arr.length - 1] : null);
	// recs returns a target's period-window rows (all rows when unpicked).
	const recs = (name, key = 'records') => per(t(name)[key] ?? [], w);
	const monName = (m) => 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ')[m.slice(5, 7) - 1];

	// stats renders label/value pairs as raised tiles.
	function stats(pairs) {
		return pairs.filter((p) => p[1] != null);
	}
</script>

{#if err}<p class="err">{err}</p>{/if}
{#if job}
	<Title v={cur.v} label={cur.full}>
		<span class="selw">
			<select aria-label="Report period" value={period} onchange={(e) => setPeriod(e.currentTarget.value)}>
				<option value="">All periods</option>
				<optgroup label="Reports">
					<option value="ytd">YTD</option>
					<option value="mtd">MTD</option>
					<option value="day">Day</option>
				</optgroup>
				{#each monthGroups as [yr, ms] (yr)}
					<optgroup label={'Months · ' + yr}>
						{#each ms as m (m)}<option value={m}>{monName(m)}</option>{/each}
					</optgroup>
				{/each}
				{#if monthGroups.length}
					<optgroup label="Years">
						{#each monthGroups as [yr] (yr)}<option value={yr}>{yr}</option>{/each}
					</optgroup>
				{/if}
			</select>
		</span>
	</Title>
	<p class="sub">{job.job.account_id} · import #{job.job.id}</p>
	{#if period === 'day'}
		<p class="note">monthly files only — no daily breakdown.</p>
	{/if}

	{#if tab === 'summary'}
		{@const nav = last(recs('nav-series'))}
		{@const attr = last(recs('attribution'))}
		<div class="grid g2">
			<Panel title="Net assets" src="nav-series" lead notes={notes('nav-series')}>
				<div class="big">{nav?.closing_nav != null ? money(nav.closing_nav) : '—'}</div>
				<div class="sub">{nav?.period ?? 'no NAV record in this set'}</div>
				<div class="sub">NAV identity exact: {nav?.identity_exact ? 'yes' : 'no'}</div>
			</Panel>
			<Panel title="P&L attribution" src="attribution" notes={notes('attribution')}>
				<Table
					rows={attr ? [...Object.entries(attr.buckets ?? {}).map(([k, v]) => ({ bucket: k, usd: v })), { bucket: 'Residual', usd: attr.residual }] : []}
					cols={[{ k: 'bucket', label: 'Bucket', right: false }, { k: 'usd', label: 'USD' }]}
				/>
			</Panel>
		</div>
		<Panel title="Checks" src="quality" notes={notes('quality')}>
			<Table rows={t('quality').checks ?? []} cols={[{ k: 'check', label: 'Check', right: false }, { k: 'passed', label: 'Passed' }, { k: 'failed', label: 'Failed' }]} />
		</Panel>
		<Panel title="Period returns" src="twr" notes={notes('twr')}>
			<Table rows={recs('twr')} max={13} />
		</Panel>
	{:else if tab === 'holdings'}
		{@const wsnap = last(per(t('weights').snapshots ?? [], w))}
		<div class="grid g2">
			<Panel title="Allocation" src="allocation · class stacks" lead notes={notes('allocation')}>
				<Table
					rows={per(t('allocation').snapshots ?? [], w).flatMap((s) => (s.classes ?? []).map((c) => ({ date: s.period_end, ...c })))}
					cols={[
						{ k: 'date', label: 'As of', right: false },
						{ k: 'class', label: 'Asset class', right: false },
						{ k: 'long', label: 'Long' },
						{ k: 'short', label: 'Short' },
						{ k: 'total', label: 'Total' },
						{ k: 'weight', label: '% of NAV', bar: true }
					]}
				/>
			</Panel>
			<Panel title="Position weights" src="weights" notes={notes('weights')}>
				<div class="sub">{wsnap ? `${wsnap.date} · NAV ${money(wsnap.nav)}` : 'no snapshot in this window'}</div>
				<Table
					rows={wsnap?.classes ?? []}
					cols={[
						{ k: 'class', label: 'Asset class', right: false },
						{ k: 'current', label: 'Current' },
						{ k: 'weight', label: '% of NAV', bar: true }
					]}
				/>
			</Panel>
			<Panel title="Leverage" src="leverage" notes={notes('leverage')}>
				{@const lev = last(per(t('leverage').snapshots ?? [], w))}
				<div class="grid g4">
					{#each stats([['Gross/NAV', lev?.gross_over_nav], ['Net/NAV', lev?.net_over_nav], ['Cash', lev?.cash_total], ['NAV', lev?.nav]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Cash coverage" src="cash-coverage" notes={notes('cash-coverage')}>
				<Table rows={per(t('cash-coverage').periods ?? [], w)} max={13} />
			</Panel>
			<Panel title="FX exposure" src="fx-exposure" notes={notes('fx-exposure')}>
				<Table rows={per(t('fx-exposure').months ?? [], w)} max={13} />
			</Panel>
			<Panel title="Symbol P&L" src="symbol-pnl" notes={notes('symbol-pnl')}>
				<Table rows={t('symbol-pnl').symbols ?? []} max={25} />
			</Panel>
		</div>
	{:else if tab === 'perf'}
		{@const chain = t('twr').chain}
		{@const x = last(recs('xirr'))}
		<div class="grid g2">
			<Panel title="Chain" src="twr" lead notes={notes('twr')}>
				<div class="grid g4">
					{#each stats([['Cumulative', chain?.cumulative_return], ['Annualized', chain?.return_annualized], ['Periods', chain?.periods], ['Years', chain?.years]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
				<div class="sub">chain is computed over the whole import, never per pick</div>
			</Panel>
			<Panel title="Money-weighted" src="xirr" notes={notes('xirr')}>
				<div class="grid g4">
					{#each stats([['XIRR ann.', x?.xirr_annualized], ['P&L', x?.pnl], ['Flows net', x?.flows_net], ['TWR approx', x?.twr_approx]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Risk ratios" src="risk-ratios (rf)" notes={notes('risk-ratios')}>
				{@const r = last(per(t('risk-ratios').series ?? [], w))}
				<div class="grid g4">
					{#each stats(Object.entries(r ?? {}).filter(([, v]) => typeof v === 'number')).slice(0, 4) as [key, v]}
						<div><span class="sub">{key.replaceAll('_', ' ')}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
		</div>
		<Panel title="Risk series" src="risk-series" notes={notes('risk-series')}>
			<Table
				rows={per(t('risk-series').series ?? [], w)}
				cols={[
					{ k: 'grain', right: false },
					{ k: 'points' },
					{ k: 'from' },
					{ k: 'to' },
					{ k: 'volatility_annualized' },
					{ k: 'max_drawdown' },
					{ k: 'peak_date' },
					{ k: 'trough_date' }
				]}
				max={13}
			/>
		</Panel>
		<Panel title="Tail risk" src="tail-risk" notes={notes('tail-risk')}>
			<!-- one row per (series, alpha level): the levels list is the payload -->
			<Table
				rows={per(t('tail-risk').series ?? [], w).flatMap((s) =>
					(s.levels ?? []).map((l) => ({ grain: s.grain, from: s.from, to: s.to, ...l }))
				)}
				max={13}
			/>
		</Panel>
		<Panel title="Economics" src="economics" notes={notes('economics')}>
			<Table rows={recs('economics')} />
		</Panel>
	{:else if tab === 'income'}
		{@const dv = t('dividends')}
		{@const it = t('interest')}
		{@const ic = t('idle-cash')}
		<div class="grid g2">
			<Panel title="Dividends" src="dividends" lead notes={notes('dividends')}>
				<div class="big">{money(dv.trailing_12m?.net)}</div>
				<div class="sub">trailing {dv.trailing_12m?.months ?? 0} months net</div>
				<Table rows={per(dv.net_by_pay_month ?? [], w)} max={14} />
			</Panel>
			<Panel title="Interest" src="interest" notes={notes('interest')}>
				<div class="grid g4">
					{#each stats([['Received', it.received_usd], ['Paid', it.paid_usd], ['Net', it.net], ['Rows', it.rows]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Idle cash" src="idle-cash" notes={notes('idle-cash')}>
				<div class="grid g4">
					{#each stats([['Min', ic.sweep_posted_rate?.min], ['Median', ic.sweep_posted_rate?.median], ['Max', ic.sweep_posted_rate?.max], ['Banks', (ic.sweep_posted_rate?.banks ?? []).join(' ')]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Income by account-year" src="income" notes={notes('income')}>
				<Table rows={recs('income', 'account_years')} />
			</Panel>
			<Panel title="Dividend symbols" src="dividends" notes={notes('dividends')}>
				<Table rows={dv.symbols ?? []} />
			</Panel>
		</div>
	{:else if tab === 'costs'}
		{@const bf = t('borrow-fees')}
		<div class="grid g2">
			<Panel title="Borrow fees" src="borrow-fees" notes={notes('borrow-fees')}>
				<div class="grid g4">
					{#each stats([['Fee', bf.total?.fee], ['Symbol-days', bf.total?.symbol_days], ['Symbols', bf.total?.symbols], ['Blocks', bf.blocks]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
				<Table rows={bf.symbols ?? []} />
			</Panel>
			<Panel title="Financing legs" src="financing-legs" notes={notes('financing-legs')}>
				<Table
					rows={(t('financing-legs').legs ?? []).flatMap((l) =>
						(l.buckets ?? []).map((b) => ({ account: l.account, ...b }))
					)}
				/>
			</Panel>
			<Panel title="Cost lines by account-year" src="income" lead notes={notes('income')}>
				<Table rows={recs('income', 'account_years')} />
			</Panel>
		</div>
	{:else if tab === 'tax'}
		<div class="grid g2">
			<Panel title="Wash sales" src="wash-sales" lead notes={notes('wash-sales')}>
				<Table rows={t('wash-sales').symbols ?? []} />
			</Panel>
			<Panel title="Basis reconciliation" src="basis-recon" notes={notes('basis-recon')}>
				<Table rows={t('basis-recon').symbols ?? []} />
			</Panel>
		</div>
		<Panel title="Realized short/long term" src="realized-stlt" notes={notes('realized-stlt')}>
			<Table rows={recs('realized-stlt', 'account_years')} />
		</Panel>
	{:else if tab === 'trading'}
		{@const tr = t('trades')}
		<div class="grid g2">
			<Panel title="Fill structure" src="trades" notes={notes('trades')}>
				<div class="grid g4">
					{#each stats([['Fills', tr.fills], ['Blocks', tr.blocks], ['Transfers', tr.transfers], ['Closes matched', tr.closes_matched]]) as [label, v]}
						<div><span class="sub">{label}</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Holding time" src="trades" notes={notes('trades')}>
				<div class="grid g4">
					{#each stats([['p25', tr.hold_seconds?.p25], ['p50', tr.hold_seconds?.p50], ['p75', tr.hold_seconds?.p75], ['p90', tr.hold_seconds?.p90]]) as [label, v]}
						<div><span class="sub">{label} s</span><div class="big">{cell(v)}</div></div>
					{/each}
				</div>
			</Panel>
			<Panel title="Flow timing" src="flow-timing" notes={notes('flow-timing')}>
				<Table rows={per(t('flow-timing').events ?? [], w)} max={13} />
			</Panel>
			<Panel title="Fills by hour" src="trades" notes={notes('trades')}>
				<Table rows={tr.hours ?? []} max={30} />
			</Panel>
			<Panel title="Futures roll cost" src="roll-yield" notes={notes('roll-yield')}>
				<Table rows={t('roll-yield').rolls ?? []} />
			</Panel>
		</div>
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
			<Panel title="Ticker map" src="ticker-map" notes={notes('ticker-map')}>
				<Table
					rows={Object.entries(t('ticker-map').sections ?? {}).map(([s, v]) => ({ section: s, ...v }))}
					cols={[{ k: 'section', label: 'Section', right: false }]}
				/>
			</Panel>
		</div>
		<Panel title="Family stated" src="family-stated" notes={notes('family-stated')}>
			<Table
				rows={(t('family-stated').families ?? []).map((f) => ({ ...f, members: (f.members ?? []).join(' ') }))}
				cols={[
					{ k: 'account', right: false },
					{ k: 'marker', right: false },
					{ k: 'account_type', right: false },
					{ k: 'capabilities', right: false },
					{ k: 'members', right: false },
					{ k: 'files' },
					{ k: 'nav_files' },
					{ k: 'combined_nav_files' }
				]}
			/>
		</Panel>
	{/if}

	<footer class="sub">
		targets: {job.job.targets.length} · status: {job.job.status} ·
		report JSON is statementkit output, verbatim
	</footer>
{/if}

<style>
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
	.g4 {
		grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
	}
	footer {
		margin-top: 22px;
	}
</style>
