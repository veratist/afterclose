<script>
	// The Instruments page: vocabulary when nothing is picked, one ledger
	// for one pick, ONE aggregate group ledger for two or more (D10) —
	// never stacked per-symbol blocks. Sums are additive rows only;
	// non-additive values print nothing (D1). Every card is the existing
	// card's rows filtered to the pick; a pick absent from a family prints
	// the honest empty line beside the book rows (the mockup's law).
	import AnalysisCharts from './AnalysisCharts.svelte';
	import Panel from './Panel.svelte';
	import Table from './Table.svelte';
	import { classCounts, classOf, identityOf, vocabOf } from './instruments.js';
	import { per, windowSub } from './period.js';
	import { money, cell, pct } from './fmt.js';
	import { series, ownSeries, lit, num } from './series.js';

	let {
		syms = '', frag = {}, sources = null, w = null, setsyms = null,
		seriesAccount = '', strict = true
	} = $props();
	const t = (n) => frag?.[n] ?? {};
	const has = (n) => t(n) && Object.keys(t(n)).length > 0;

	const vocab = $derived(vocabOf(frag, w));
	// Roster under All periods: when a window pick collapses the roster to
	// zero while the book itself is not empty, explain the evidence law.
	const vocabAll = $derived(vocabOf(frag, null));
	const picked = $derived(syms.split(',').filter(Boolean));
	const isGroup = $derived(picked.length > 1);
	const one = $derived(isGroup ? '' : picked[0] ?? '');

	const chrono = (arr) =>
		arr.slice().sort((a, b) => (String(a.period_from) < String(b.period_from) ? -1 : 1));
	const stats = (pairs) => pairs.filter((p) => p[2] != null);
	// Coverage sub, same helper as ReportGrid (wide for undated aggregates).
	const wsub = (name, wide = false) => windowSub(sources, name, wide);
	// One status law per symbol for the whole tab: the NEWEST holdings
	// snapshot in the window IS the open book (per-symbol flex/PA rows);
	// else is_open on the symbol-pnl or contribution row (the two books can
	// disagree across a multi-file session; open in either is open); a
	// symbol in none of them has no status.
	const openSp = $derived(bySymbol(bookRows('symbol-pnl')));
	const openCo = $derived(rowsByName('contribution'));
	const statusOf = (sym) => {
		if (holdBy.has(sym)) return 'open';
		const p = openSp.get(sym), c = openCo.get(sym);
		if (!p && !c) return null;
		return p?.is_open || c?.is_open ? 'open' : 'closed';
	};
	const withStatus = (r) => ({ ...r, is_open: statusOf(r.symbol) });
	// Notes print once per tab: pick the lines this card explains; a
	// reworded upstream line (pick matches nothing) fails open and the
	// target's full notes print here.
	const notesFor = (name, pick) => {
		const all = t(name).notes ?? [];
		const got = all.filter((n) => pick.some((p) => n.startsWith(p)));
		return got.length ? got : all;
	};

	// Per-symbol row lists, window-masked (undated lists survive any
	// pick; 'day' drops everything).
	const rowsFor = (name, key = 'symbols') =>
		(per(t(name)[key] ?? [], w) ?? []).filter((r) => picked.includes(r.symbol));
	const bookRows = (name, key = 'symbols') => per(t(name)[key] ?? [], w) ?? [];

	// Newest holdings record per symbol in the window (per() masks as_of).
	const holdBy = $derived.by(() => {
		const m = new Map();
		for (const r of per(t('holdings').records ?? [], w)) {
			const prev = m.get(r.symbol);
			if (r.symbol && (!prev || String(r.as_of) > String(prev.as_of))) m.set(r.symbol, r);
		}
		return m;
	});
	// Newest weights symbol row per symbol in the window — the weight tile
	// fallback; never combined with a holdings field, never a ratio.
	const weightBy = $derived.by(() => {
		const m = new Map();
		for (const s of per(t('weights').snapshots ?? [], w))
			for (const r of s?.symbols ?? [])
				if (r?.symbol && (!m.has(r.symbol) || String(m.get(r.symbol).date) < String(s.date)))
					m.set(r.symbol, { ...r, date: s.date ?? '' });
		return m;
	});

	// --- ledger values -----------------------------------------------------
	const memberMv = $derived(picked.map((s) => holdBy.get(s)?.market_value ?? null));
	const leadMv = $derived(memberMv.some((v) => v != null) ? memberMv.reduce((a, v) => a + (v ?? 0), 0) : null);
	const mvBlanks = $derived(memberMv.filter((v) => v == null).length);
	const asOfLead = $derived(
		picked.map((s) => String(holdBy.get(s)?.as_of ?? '')).sort().pop() || ''
	);
	const sumOf = (map, key) => {
		const vals = picked.map((s) => map.get(s)?.[key] ?? null);
		return vals.some((v) => v != null) ? vals.reduce((a, v) => a + (v ?? 0), 0) : null;
	};
	const sumBook = (name, key) => {
		const vals = bookRows(name).map((r) => r?.[key] ?? null);
		return vals.some((v) => v != null) ? vals.reduce((a, v) => a + (v ?? 0), 0) : null;
	};
	const sumWeight = () => {
		const vals = picked.map((s) => holdBy.get(s)?.weight ?? weightBy.get(s)?.weight ?? null);
		return vals.some((v) => v != null) ? vals.reduce((a, v) => a + (v ?? 0), 0) : null;
	};
	const leadTitle = $derived(isGroup ? `Instrument group · ${picked.length} picked` : `Instrument · ${one}`);
	const idLine = $derived.by(() => {
		if (isGroup)
			return picked
				.slice(0, 8)
				.map((s) => {
					const id = identityOf(frag, s);
					return [s, id.instrument, id.sector].filter(Boolean).join(' ');
				})
				.join(' · ') + (picked.length > 8 ? ` +${picked.length - 8} more` : '');
		const id = identityOf(frag, one);
		return [id.description, id.instrument, id.sector, id.currency].filter(Boolean).join(' · ');
	});
	const single = $derived(isGroup ? {} : holdBy.get(one) ?? {});
	const tiles = $derived(
		isGroup
			? stats([
					['Market value', 'market_value', leadMv],
					['Cost basis', 'cost_basis', sumOf(holdBy, 'cost_basis')],
					['Unrealized', 'unrealized_pnl', sumOf(holdBy, 'unrealized_pnl')],
					['Combined weight', 'weight', sumWeight()],
					['Contribution', 'contribution_pct', sumOf(rowsByName('contribution'), 'contribution_pct')],
					['All-in (book)', 'all_in', sumOf(bySymbol(bookRows('symbol-pnl')), 'all_in')]
				])
			: stats([
					['Quantity', 'quantity', single.quantity],
					['Close price', 'close_price', single.close_price],
					['Market value', 'market_value', single.market_value],
					['Cost basis', 'cost_basis', single.cost_basis],
					['Unrealized', 'unrealized_pnl', single.unrealized_pnl],
					['Avg weight', 'weight', single.weight ?? weightBy.get(one)?.weight ?? null]
				])
	);
	function bySymbol(rows) {
		const m = new Map();
		for (const r of rows ?? []) if (r?.symbol) m.set(r.symbol, r);
		return m;
	}
	function rowsByName(name) {
		return bySymbol(per(t(name).records ?? [], w));
	}

	// --- snapshot history (symbol-grained series, step-02 rows) -----------
	let ser = $state({});
	$effect(() => {
		const acct = seriesAccount;
		if (!acct || !picked.length) return;
		const read = strict ? ownSeries : series;
		for (const tg of ['holdings', 'weights'])
			read(tg, acct).then((p) => (ser = { ...ser, [tg]: p })).catch(() => {});
	});
	// A group line sums a date only when EVERY picked symbol reported it —
	// a partial book is not a group total. Labels join the stored literals.
	function histRows(target, key) {
		const byDate = new Map();
		for (const p of ser[target] ?? []) {
			if (!picked.includes(p.dim)) continue;
			const d = p.period_to || p.period_from;
			const v = num(p.rec, key);
			if (!d || v == null) continue;
			const m = byDate.get(d) ?? { n: 0, num: 0, parts: [] };
			m.n += 1;
			m.num += v;
			m.parts.push(lit(p.rec, key));
			byDate.set(d, m);
		}
		return [...byDate]
			.filter(([, m]) => m.n === picked.length)
			.map(([d, m]) => ({ period_from: d, period_to: d, x: d, raw: m.parts.join(' + '), num: m.num }));
	}
	const histValue = $derived(
		chrono(per(histRows('holdings', 'market_value'), w)).map((p) => ({
			...p, lab: p.raw.split(' + ').map((s) => money(parseFloat(s))).join(' + ')
		}))
	);
	const histWeight = $derived(
		chrono(per(histRows('weights', 'weight'), w)).map((p) => ({
			...p, num: p.num * 100, lab: pct(p.num)
		}))
	);
	const histSub = (pts) =>
		pts.length ? `${pts[0].x} → ${pts[pts.length - 1].x}` : '';

	// --- category card families ---------------------------------------------
	const pnlOwn = $derived(rowsFor('symbol-pnl').map(withStatus));
	const pnlBook = $derived(bookRows('symbol-pnl').map(withStatus));
	const contribOwn = $derived(rowsByName('contribution').get(one));
	const contribRows = $derived(picked.map((s) => rowsByName('contribution').get(s)).filter(Boolean).map(withStatus));
	const divOwn = $derived(rowsFor('dividends'));
	const divBook = $derived(bookRows('dividends'));
	const d12 = t('dividends').trailing_12m ?? {};
	const borrowOwn = $derived(rowsFor('borrow-fees'));
	const borrowBook = $derived(bookRows('borrow-fees'));
	const loanOwn = $derived(rowsFor('stock-loan'));
	const loanBook = $derived(bookRows('stock-loan'));
	// loan windows ARE dated (start): per() masks them like every dated row.
	const windowsOwn = $derived(per(t('stock-loan').loan_windows ?? [], w).filter((r) => picked.includes(r.symbol)));
	const windowsBook = $derived(per(t('stock-loan').loan_windows ?? [], w));
	const washOwn = $derived(rowsFor('wash-sales'));
	const washBook = $derived(bookRows('wash-sales'));
	const basisOwn = $derived(rowsFor('basis-recon'));
	const basisBook = $derived(bookRows('basis-recon'));
	const tradesAll = $derived(
		per(t('trade-summary').records ?? [], w).map((r) => ({
			symbol: r.symbol,
			bought_qty: r.bought?.quantity,
			bought_avg_price: r.bought?.avg_price,
			bought_proceeds: r.bought?.proceeds_base,
			sold_qty: r.sold?.quantity,
			sold_avg_price: r.sold?.avg_price,
			sold_proceeds: r.sold?.proceeds_base
		}))
	);
	const tradesOwn = $derived(tradesAll.filter((r) => picked.includes(r.symbol)));
	// Roll rows belong to a contract root (CLU6 → CL); picked futures roots
	// select them, and the card self-hides when no pick is a future.
	const rootOf = (c) => String(c).replace(/[FGHJKMNQUVZ]\d$/, '');
	const pickedRoots = $derived(
		new Set(picked.map((s) => rootOf(s.split(/[\s.]/)[0] ?? '')))
	);
	const anyFutures = $derived(
		picked.some((s) => identityOf(frag, s).instrument === 'Futures')
	);
	const rollBook = $derived(bookRows('roll-yield', 'rolls'));
	const rollOwn = $derived(
		rollBook.filter((r) => pickedRoots.has(rootOf(r.closing_fill ?? '')))
	);
	const showRoll = $derived(has('roll-yield') && anyFutures && rollBook.length > 0);
	// Q5 gate: the subset card rides only rows whose root equals a pick.
	const subsetRoots = $derived(
		per(t('subset-ledger').roots ?? [], w).filter((r) => pickedRoots.has(r.root))
	);

	const rightMoney = (keys) => keys.map((k) => ({ k, right: true }));
	const pnlCols = [{ k: 'symbol' }, ...rightMoney(['realized', 'delta_unrealized', 'dividends', 'borrow_fee', 'all_in']), { k: 'is_open', label: 'Status', right: false }];
	const contribCols = [{ k: 'symbol' }, ...rightMoney(['avg_weight_pct', 'return_pct', 'contribution_pct']), { k: 'is_open', label: 'Status', right: false }];
	const divCols = [{ k: 'symbol' }, ...rightMoney(['net', 'quoted_gross_rates'])];
	const borrowCols = [{ k: 'symbol' }, ...rightMoney(['days', 'peak_shares', 'fee', 'fee_per_share_day', 'fee_pct_of_value_day'])];
	const windowCols = [{ k: 'symbol' }, { k: 'start' }, { k: 'value_date' }, ...rightMoney(['collateral', 'fee_rate_pct', 'interest', 'fee'])];
	const washCols = [{ k: 'symbol' }, ...rightMoney(['loss', 'flagged', 'share'])];
	const basisCols = [{ k: 'symbol' }, ...rightMoney(['statement_cost_price', 'in_window_avg_fill', 'rel_diff_vs_statement'])];
	const rollCols = [{ k: 'flat_date' }, { k: 'closing_fill' }, { k: 'next_contract' }, ...rightMoney(['quantity', 'multiplier', 'roll_cost', 'gap_annualized'])];
	const tradeCols = [
		{ k: 'symbol' },
		{ k: 'bought_qty', label: 'Bought qty', right: true },
		{ k: 'bought_avg_price', label: 'Bought avg', right: true },
		{ k: 'bought_proceeds', label: 'Bought proceeds', right: true },
		{ k: 'sold_qty', label: 'Sold qty', right: true },
		{ k: 'sold_avg_price', label: 'Sold avg', right: true },
		{ k: 'sold_proceeds', label: 'Sold proceeds', right: true }
	];
	const subsetCols = [{ k: 'root' }, ...rightMoney(['realized', 'commissions', 'dividends', 'borrow_fee', 'total'])];

	// --- vocabulary table --------------------------------------------------
	const asOf = $derived(
		vocab.map((v) => String(holdBy.get(v.sym)?.as_of ?? '')).sort().pop() || ''
	);
	const rows = $derived(
		vocab.map((v) => {
			const h = holdBy.get(v.sym) ?? {};
			return {
				symbol: v.sym,
				description: v.description,
				instrument: v.instrument,
				sector: v.sector,
				currency: v.currency,
				is_open: statusOf(v.sym),
				market_value: h.market_value ?? null,
				unrealized_pnl: h.unrealized_pnl ?? null
			};
		})
	);
	// The instrument column is gone: the vocabulary groups by class and the
	// book tables chip each symbol (classOf below).
	const cols = [
		{ k: 'symbol' }, { k: 'description' }, { k: 'sector' },
		{ k: 'currency' }, { k: 'is_open', label: 'Status', right: false },
		{ k: 'market_value', right: true }, { k: 'unrealized_pnl', right: true }
	];
	// Class identity for a row's symbol column.
	const symClass = (r) => classOf(identityOf(frag, r.symbol).instrument);
</script>

<div class="syms">
	{#if picked.length}
		{#each picked as s (s)}
			<span class="chip">{s}
				{#if setsyms}
					<button class="chipx" aria-label={'remove ' + s}
						onclick={() => setsyms(picked.filter((x) => x !== s))}>×</button>
				{/if}
			</span>
		{/each}
		<span class="sub">picked from {vocab.length} instruments · two or more picks aggregate into one group ledger</span>
	{:else}
		<span class="chip empty">nothing picked</span>
		<span class="sub">the vocabulary below is the page until you pick</span>
	{/if}
</div>

{#if !picked.length}
	<div class="grid g2">
		<Panel title="Instruments in this book" lead=true>
			<div class="big">{vocab.length}</div>
			<div class="sub">tickers carrying their own rows in this account’s report</div>
			<div class="sub">pick instruments — one shows its ledger, two or more aggregate</div>
			<div class="sub">the cash leg is not an instrument — no ticker carries financing</div>
		</Panel>
		<Panel title={'All instruments' + (asOf ? ' · as of ' + asOf : '')} klass="span">
			{#snippet tag()}
				<span class="cstrip">
					{#each classCounts(vocab) as c (c.k)}
						<span class="cs" style={`--cls:${c.ink}`}>
							<i class="cs-mark"></i>{c.band}<b>{c.count}</b></span>
					{/each}
				</span>
			{/snippet}
			{#if w && !rows.length && vocabAll.length}
				<div class="sub">no dated per-symbol rows in this window — this book’s {vocabAll.length}
					instruments sit in undated session aggregates, visible under ‘All periods’</div>
			{:else if w && !rows.length}
				<div class="sub">no position snapshot in this window</div>
			{:else}
				<Table {rows} {cols} classOf={(v) => classOf(v.instrument)} banded/>
			{/if}
		</Panel>
	</div>
{:else}
	<Panel title={leadTitle} lead=true>
		<div class="big">{leadMv == null ? 'n/a' : '$' + money(leadMv)}</div>
		{#if asOfLead}<div class="sub">market value · as of {asOfLead}</div>{/if}
		<div class="sub">{idLine}</div>
		{#if isGroup && mvBlanks}
			<div class="sub">{mvBlanks} of {picked.length} members carry no market-value row in this window; the sum counts them as zero</div>
		{/if}
		{#if isGroup}
			<div class="sub">tiles sum the picked symbols’ rows; ratios that don’t sum print nothing</div>
		{/if}
		<div class="grid g4" style="margin-top:14px;grid-column:1/-1">
			{#each tiles as [lab, k, v]}
				<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
			{:else}
				<div class="sub">No position row for this pick in this window.</div>
			{/each}
		</div>
	</Panel>

	<div class="grid g2">
		{#if histValue.length > 1}
			<Panel title={isGroup ? 'Group market value' : 'Market value trend'}>
				<AnalysisCharts points={histValue} mode="value" kind="line" dollars
					label={isGroup ? 'Picked market value' : 'Market value'} height={220}/>
				<div class="sub">snapshots · {histSub(histValue)}</div>
			</Panel>
		{/if}
		{#if histWeight.length > 1}
			<Panel title={isGroup ? 'Combined weight trend' : 'Weight trend'}>
				<AnalysisCharts points={histWeight} mode="value" kind="line"
					label="Weight of NAV" unit="%" height={220}/>
				<div class="sub">snapshots · {histSub(histWeight)}</div>
			</Panel>
		{/if}
		{#if histValue.length < 2 && histWeight.length < 2}
			<Panel title="Snapshot history" klass="span">
				<p class="sub">No snapshot history for this pick in this window.</p>
			</Panel>
		{/if}
	</div>

	{#if has('symbol-pnl')}
		<Panel title={isGroup ? 'Period P&L · book' : 'Period P&L'} klass="span"
			notes={notesFor('symbol-pnl', ['only the all_in column', 'borrow fee kept'])}>
			{#if wsub('symbol-pnl')}<div class="sub">{wsub('symbol-pnl')}</div>{/if}
			{#if isGroup && pnlBook.length}
				<Table rows={pnlBook} cols={pnlCols} classOf={symClass}/>
			{:else if pnlOwn.length}
				<Table rows={pnlOwn} cols={pnlCols} classOf={symClass}/>
			{:else}
				<div class="sub">no symbol-pnl row for {one} in this book ({pnlOwn.length} of
					{pnlBook.length} symbol rows){pnlBook.length ? ' — book rows below' : ''}</div>
				{#if pnlBook.length}<Table rows={pnlBook} cols={pnlCols} classOf={symClass}/>{/if}
			{/if}
		</Panel>
	{/if}

	<div class="grid g2">
		{#if has('contribution')}
			<Panel title={isGroup ? 'Contribution · picked symbols' : 'Contribution'}
				notes={notesFor('contribution', ['Total subtotal rows excluded'])}>
				{#if wsub('contribution', true)}<div class="sub">{wsub('contribution', true)}</div>{/if}
				{#if isGroup}
					<div class="grid g4">
						{#each stats([['Combined avg weight', 'avg_weight_pct', sumOf(rowsByName('contribution'), 'avg_weight_pct')], ['Contribution', 'contribution_pct', sumOf(rowsByName('contribution'), 'contribution_pct')]]) as [lab, k, v]}
							<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
						{/each}
					</div>
					{#if contribRows.length}<div style="margin-top:10px"><Table rows={contribRows} cols={contribCols} classOf={symClass}/></div>{/if}
				{:else if contribOwn}
					<div class="grid g4">
						{#each stats([['Avg weight', 'avg_weight_pct', contribOwn.avg_weight_pct], ['Return', 'return_pct', contribOwn.return_pct], ['Contribution', 'contribution_pct', contribOwn.contribution_pct]]) as [lab, k, v]}
							<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
						{/each}
					</div>
					<div class="sub">status: {statusOf(one)}
						· realized {money(contribOwn.realized_pnl)} · unrealized {money(contribOwn.unrealized_pnl)}</div>
				{:else}
					<div class="sub">no contribution row for {one} in this book</div>
				{/if}
			</Panel>
		{/if}
		{#if has('dividends')}
			<Panel title={isGroup ? 'Dividends · book' : 'Dividends'}
				notes={notesFor('dividends', ['accruals and postings', 'Gross Rate is IB'])}>
				{#if wsub('dividends')}<div class="sub">{wsub('dividends')}</div>{/if}
				<div class="big">{isGroup ? (d12.net == null ? '—' : '$' + money(d12.net)) : (divOwn.length ? '$' + money(divOwn.reduce((a, r) => a + (r.net ?? 0), 0)) : '—')}</div>
				{#if isGroup && d12.net != null}
					<div class="sub">trailing-12m net{d12.run_rate_monthly != null ? ' · run-rate ' + money(d12.run_rate_monthly) + '/month' : ''}{t('dividends').calendar_view ? ' · calendar: ' + t('dividends').calendar_view : ''}</div>
				{/if}
				{#if isGroup || !divOwn.length}
					{#if !isGroup}<div class="sub">no dividend rows for {one}{divBook.length ? ' · book rows below' : ' in this book'}</div>{/if}
					{#if divBook.length}<Table rows={divBook} cols={divCols} classOf={symClass}/>{/if}
				{:else}
					<Table rows={divOwn} cols={divCols} classOf={symClass}/>
				{/if}
			</Panel>
		{/if}
	</div>

	<div class="grid g2">
		{#if (has('stock-loan') || has('borrow-fees')) && loanBook.length + borrowBook.length + windowsBook.length > 0}
			<Panel title={isGroup ? 'Costs · book' : 'Costs'}
				notes={[...notesFor('stock-loan', ['interest and fee are different']),
					...notesFor('borrow-fees', ['statement P&L is gross'])]}>
				{#if wsub('stock-loan')}<div class="sub">{wsub('stock-loan')}</div>{/if}
				{#if !isGroup && !loanOwn.length && !borrowOwn.length}
					<div class="sub">no cost rows for {one} · book rows below</div>
				{/if}
				{#if isGroup || !loanOwn.length}
					<div class="grid g4">
						{#each stats([['Fees earned', 'fee_earned', sumBook('stock-loan', 'fee_earned')], ['Lending income', 'total_lending_income', sumBook('stock-loan', 'total_lending_income')], ['Interest paid', 'interest_paid_to_customer', sumBook('stock-loan', 'interest_paid_to_customer')]]) as [lab, k, v]}
							<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
						{/each}
					</div>
				{:else}
					<div class="grid g4">
						{#each stats([['Fees earned', 'fee_earned', loanOwn[0].fee_earned], ['Lending income', 'total_lending_income', loanOwn[0].total_lending_income], ['Yield on collateral', 'annualized_yield_on_collateral', loanOwn[0].annualized_yield_on_collateral], ['Interest paid', 'interest_paid_to_customer', loanOwn[0].interest_paid_to_customer]]) as [lab, k, v]}
							<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
						{/each}
					</div>
				{/if}
				{#if borrowOwn.length || (isGroup && borrowBook.length)}
					<div class="sub" style="margin:14px 0 2px">Borrow fees{isGroup ? ' · book' : ''}</div>
					<Table cap rows={isGroup ? borrowBook : borrowOwn} cols={borrowCols} classOf={symClass}/>
				{/if}
				{#if isGroup || !windowsOwn.length}
					{#if windowsBook.length}
						<div class="sub" style="margin:14px 0 2px">Loan windows · book</div>
						<Table cap rows={windowsBook} cols={windowCols} classOf={symClass}/>
					{/if}
				{:else}
					{#if windowsOwn.length}
						<div class="sub" style="margin:14px 0 2px">Loan windows</div>
						<Table cap rows={windowsOwn} cols={windowCols} classOf={symClass}/>
					{/if}
				{/if}
			</Panel>
		{/if}
		{#if (has('wash-sales') || has('basis-recon')) && washBook.length + basisBook.length > 0}
			<Panel title={isGroup ? 'Wash sales & basis · book' : 'Wash sales & basis'}
				notes={notesFor('wash-sales', ['upper bound on probable'])}>
				{#if wsub('wash-sales')}<div class="sub">{wsub('wash-sales')}</div>{/if}
				{#if !isGroup && !washOwn.length && !basisOwn.length}
					<div class="sub">no rows for {one} · book rows below</div>
				{/if}
				{#if isGroup && (t('wash-sales').totals?.loss != null || t('wash-sales').totals?.flagged_upper_bound != null)}
					<div class="grid g4">
						<div><span class="sub">Wash loss (book)</span><div class="big">{money(t('wash-sales').totals?.loss)}</div></div>
						<div><span class="sub">Flagged upper bound</span><div class="big">{money(t('wash-sales').totals?.flagged_upper_bound)}</div></div>
					</div>
				{/if}
				{#if washOwn.length}
					<Table rows={washOwn} cols={washCols} classOf={symClass}/>
				{:else if washBook.length}
					<Table rows={washBook} cols={washCols} classOf={symClass}/>
				{/if}
				{#if basisOwn.length || basisBook.length}
					<div class="sub" style="margin:14px 0 2px">Basis reconciliation · compared: {t('basis-recon').compared ?? '—'}</div>
					<Table rows={isGroup || !basisOwn.length ? basisBook : basisOwn} cols={basisCols} classOf={symClass}/>
				{/if}
			</Panel>
		{/if}
	</div>

	<div class="grid g2">
		{#if showRoll}
			<Panel title={isGroup ? 'Futures roll · book' : 'Futures roll'} klass={has('trade-summary') ? '' : 'span'}
				notes={notesFor('roll-yield', ['rolls are inferred'])}>
				{#if wsub('roll-yield')}<div class="sub">{wsub('roll-yield')}</div>{/if}
				<Table rows={isGroup || !rollOwn.length ? rollBook : rollOwn} cols={rollCols}/>
				{#if t('roll-yield').total_roll_cost != null}
					<div class="sub">book total roll cost {money(t('roll-yield').total_roll_cost)}</div>
				{/if}
			</Panel>
		{/if}
		{#if has('trade-summary')}
			<Panel title={isGroup ? 'Trades in window · book' : 'Trades in window'} klass={showRoll ? '' : 'span'}>
				{#if wsub('trade-summary', true)}<div class="sub">{wsub('trade-summary', true)}</div>{/if}
				{#if isGroup}
					<Table cap rows={tradesAll} cols={tradeCols} classOf={symClass}/>
				{:else if tradesOwn.length}
					<Table rows={tradesOwn} cols={tradeCols} classOf={symClass}/>
				{:else}
					<div class="sub">no trade-summary row for {one} in this book</div>
				{/if}
			</Panel>
		{/if}
	</div>

	{#if subsetRoots.length}
		<Panel title={'Subset ledger · ' + subsetRoots.map((r) => r.root).join(', ')} klass="span">
			<Table rows={subsetRoots} cols={subsetCols}/>
		</Panel>
	{/if}
{/if}

<style>
	.syms{ display:flex; align-items:center; gap:8px; flex-wrap:wrap; margin:0 0 16px; }
	.chip{ display:inline-flex; align-items:center; gap:6px; padding:3px 5px 3px 10px;
		border:1px solid var(--edge); border-radius:999px; background:var(--panel); font-size:.9rem; }
	.chipx{ border:0; background:transparent; color:var(--text-2); font:inherit; font-size:1rem;
		line-height:1; padding:0 4px; border-radius:6px; cursor:pointer; }
	.chipx:hover{ background:var(--groove); color:var(--text-1); }
	.chip.empty{ background:none; border-style:dashed; color:var(--text-3); font-weight:500; }
	.sub{ font-size:.86rem; color:var(--text-2); }
</style>
