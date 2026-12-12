<script>
	// The Instruments page: vocabulary when nothing is picked, one ledger
	// for one pick, ONE aggregate group ledger for two or more (D10) —
	// never stacked per-symbol blocks. Sums are additive rows only;
	// non-additive values print nothing (D1).
	import AnalysisCharts from './AnalysisCharts.svelte';
	import Panel from './Panel.svelte';
	import Table from './Table.svelte';
	import { identityOf, vocabOf } from './instruments.js';
	import { per } from './period.js';
	import { money, cell, pct } from './fmt.js';
	import { series, ownSeries, lit, num } from './series.js';

	let {
		syms = '', frag = {}, w = null, setsyms = null,
		seriesAccount = '', strict = true
	} = $props();
	const t = (n) => frag?.[n] ?? {};

	const vocab = $derived(vocabOf(frag, w));
	const picked = $derived(syms.split(',').filter(Boolean));
	const isGroup = $derived(picked.length > 1);

	const chrono = (arr) =>
		arr.slice().sort((a, b) => (String(a.period_from) < String(b.period_from) ? -1 : 1));
	const stats = (pairs) => pairs.filter((p) => p[2] != null);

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
	// Session-level per-symbol money lists (undated; per() already kept or
	// dropped these with the window pick).
	const pnlBy = $derived(rowBy(per(t('symbol-pnl').symbols ?? [], w)));
	const contribBy = $derived(rowBy(per(t('contribution').records ?? [], w)));
	function rowBy(rows) {
		const m = new Map();
		for (const r of rows ?? []) if (r?.symbol) m.set(r.symbol, r);
		return m;
	}

	// --- ledger values -----------------------------------------------------
	// Lead headline: summed newest market value; blanks count as zero and
	// the card says how many (group law).
	const memberMv = $derived(picked.map((s) => holdBy.get(s)?.market_value ?? null));
	const leadMv = $derived(memberMv.some((v) => v != null) ? memberMv.reduce((a, v) => a + (v ?? 0), 0) : null);
	const mvBlanks = $derived(memberMv.filter((v) => v == null).length);

	const sumOf = (map, key) => {
		const vals = picked.map((s) => map.get(s)?.[key] ?? null);
		return vals.some((v) => v != null) ? vals.reduce((a, v) => a + (v ?? 0), 0) : null;
	};
	const sumWeight = () => {
		const vals = picked.map((s) => holdBy.get(s)?.weight ?? weightBy.get(s)?.weight ?? null);
		return vals.some((v) => v != null) ? vals.reduce((a, v) => a + (v ?? 0), 0) : null;
	};
	const leadTitle = $derived(isGroup ? `${picked.length} instruments` : picked[0]);
	const idLine = $derived.by(() => {
		if (isGroup)
			return picked.slice(0, 8).join(', ') + (picked.length > 8 ? ` +${picked.length - 8} more` : '');
		const id = identityOf(frag, picked[0]);
		const h = holdBy.get(picked[0]);
		return [id.description, id.instrument, id.sector, id.currency, h?.as_of ? 'as of ' + h.as_of : '']
			.filter(Boolean)
			.join(' · ');
	});
	const single = $derived(isGroup ? {} : holdBy.get(picked[0]) ?? {});
	const tiles = $derived(
		isGroup
			? stats([
					['Market value', 'market_value', leadMv],
					['Cost basis', 'cost_basis', sumOf(holdBy, 'cost_basis')],
					['Unrealized', 'unrealized_pnl', sumOf(holdBy, 'unrealized_pnl')],
					['Combined weight', 'weight', sumWeight()],
					['Contribution', 'contribution_pct', sumOf(contribBy, 'contribution_pct')],
					['All-in (book)', 'all_in', sumOf(pnlBy, 'all_in')]
				])
			: stats([
					['Qty', 'quantity', single.quantity],
					['Close', 'close_price', single.close_price],
					['Market value', 'market_value', single.market_value],
					['Cost basis', 'cost_basis', single.cost_basis],
					['Unrealized', 'unrealized_pnl', single.unrealized_pnl],
					['Weight', 'weight', single.weight ?? weightBy.get(picked[0])?.weight ?? null]
				])
	);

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
	const histValue = $derived(chrono(per(histRows('holdings', 'market_value'), w)));
	const histWeight = $derived(
		chrono(per(histRows('weights', 'weight'), w)).map((p) => ({
			...p, num: p.num * 100, lab: pct(p.num)
		}))
	);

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
				market_value: h.market_value ?? null,
				unrealized_pnl: h.unrealized_pnl ?? null
			};
		})
	);
	const cols = [
		{ k: 'symbol' }, { k: 'description' }, { k: 'instrument' }, { k: 'sector' },
		{ k: 'currency' },
		{ k: 'market_value', right: true }, { k: 'unrealized_pnl', right: true }
	];

	const notes = [
		'market_value is derived: Value × FXRateToBase (the export prints Value in the position’s own currency)',
		'Interest, Withholding Tax, Deposits & Withdrawals, Transfers and every NAV/TWR number carry no ticker: no selection can price financing or a return denominator',
		'total/subtotal rows are excluded upstream: nothing summed here is a report subtotal'
	];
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
		<Panel title={'All instruments' + (asOf ? ' · as of ' + asOf : '')} klass="span" {notes}>
			<Table {rows} {cols}/>
		</Panel>
	</div>
{:else}
	<div class="grid g2">
		<Panel title={leadTitle} lead=true>
			<div class="big">{leadMv == null ? 'n/a' : '$' + money(leadMv)}</div>
			<div class="sub">{idLine}</div>
			{#if isGroup && mvBlanks}
				<div class="sub">{mvBlanks} of {picked.length} members carry no market-value row in this window; the sum counts them as zero</div>
			{/if}
			<div class="grid g4" style="margin-top:14px">
				{#each tiles as [lab, k, v]}
					<div><span class="sub">{lab}</span><div class="big">{cell(v, k)}</div></div>
				{:else}
					<div class="sub">No position row for this pick in this window.</div>
				{/each}
			</div>
		</Panel>
		<Panel title="Snapshot history" klass="span">
			{#if histValue.length > 1}
				<AnalysisCharts points={histValue} mode="value" kind="line" label="Market value" height={220}/>
			{:else if histWeight.length > 1}
				<AnalysisCharts points={histWeight} mode="value" kind="line" label="Weight" unit="%" height={220}/>
			{:else}
				<p class="sub">No snapshot history for this pick in this window.</p>
			{/if}
			{#if histValue.length > 1 && histWeight.length > 1}
				<div style="margin-top:12px">
					<AnalysisCharts points={histWeight} mode="value" kind="line" label="Weight" unit="%" height={180}/>
				</div>
			{/if}
		</Panel>
	</div>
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
