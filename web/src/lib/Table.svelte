<script>
	import { getContext } from 'svelte';
	import { cell, kind, label, isAlloc, isPnl, negable, prevOf, esc, signOf } from '$lib/fmt.js';
	import { parseQ, formatQ, foldQ } from '$lib/query.js';
	import { dayOnly } from '$lib/period.js';
	import Seal from '$lib/Seal.svelte';

	// rows: plain objects (or scalars under `key`); cols: optional
	// [{k, label, right?, bar?, sign?, unit?}] — default = keys of first row.
	// unit: a seal ($ money, # count) printed beside the header label.
	// Values format through fmt.js cell() by column key.
	// bar: fill |v|/max beside the exact number (isAlloc keys default on;
	// the track centres on 0 when the column can go negative).
	// sign: ▲/▼ mark following the DISPLAYED number (isPnl keys default on).
	// cap: tighten the scroll box. foot: totals row pinned to the bottom.
	// The body virtualizes: spacer rows carry the full scroll height and
	// only the visible slice (+overscan) mounts on one measured row height.
	let {
		rows = [], cols = null, cap = false, foot = null,
		fetchRows = null, count = null, win = undefined, search = true,
		classOf = null, // (row) => class descriptor (instruments.js classOf)
		banded = false // unsorted local rows group under per-class tint bands
	} = $props();

	let columns = $derived(
		cols ??
			(Array.isArray(rows) && rows.length && typeof rows[0] === 'object'
				? Object.keys(rows[0]).map((k) => ({ k, label: label(k) }))
				: srvKeys())
	);

	const OVERSCAN = 10;
	let rowH = $state(0);
	let boxH = $state(0);
	let top = $state(0);
	let all = $derived(Array.isArray(rows) ? rows : []);

	// Three states per column: none -> ascending -> descending -> none.
	// A fresh column enters on its default direction (money reads
	// top-down: desc first); the second click flips, the third releases
	// (source order returns; on a banded table, the class bands return).
	let sort = $state({ k: '', dir: 'asc' });
	function clickSort(c) {
		const first = kind(c.k) === 'money' ? 'desc' : 'asc';
		if (sort.k !== c.k) {
			sort = { k: c.k, dir: first };
			return;
		}
		if (sort.dir === first) sort.dir = first === 'asc' ? 'desc' : 'asc';
		else sort = { k: '', dir: 'asc' };
	}

	// Comparator rule: both-sides numeric on the raw value, else
	// case-folded string; missing values sit last in BOTH directions;
	// ties keep fragment order (V8 sort is stable).
	const missing = (v) => v === '' || v == null;
	function cmp(x, y, dir) {
		if (missing(x) || missing(y)) return missing(x) && missing(y) ? 0 : missing(x) ? 1 : -1;
		const s = dir === 'asc' ? 1 : -1;
		if (!Number.isNaN(Number(x)) && !Number.isNaN(Number(y))) return s * (Number(x) - Number(y));
		const a = String(x).toLowerCase(), b = String(y).toLowerCase();
		return s * (a < b ? -1 : a > b ? 1 : 0);
	}
	let sorted = $derived.by(() =>
		sort.k ? [...all].sort((p, q) => cmp(p?.[sort.k], q?.[sort.k], sort.dir)) : all
	);

	// Head search: the card head — Panel's 'panel-head' context —
	// carries the single field and the count. One input for the whole
	// table; setq paints at once and applies 200ms later. query.js parses
	// the box text: bare terms AND over folded substrings across the
	// non-masked columns; col:"value" terms OR within a column and AND
	// across, equalling the column's displayed cell text (folded).
	// store/rows.go rowMatches is the server twin. search={false} opts a
	// table out (a card with two visible tables keeps one field, one
	// driver).
	const head = getContext('panel-head', null);
	const wired = head && search;
	let qApplied = $state('');
	let timer = 0;
	function setq(v) {
		if (head) head.q = v;
		clearTimeout(timer);
		timer = setTimeout(() => (qApplied = v), 200);
	}
	$effect(() => {
		if (!wired) return;
		head.onq = setq;
		return () => (head.onq = null);
	});
	const fold = foldQ;
	const NOMASK = new Set(['account', 'members']);
	// is_open prints a synthesized label (openFlag maps), not the stored
	// value; masked columns never filter.
	const SYNTH = new Set(['is_open']);
	const colName = (c) => c.label ?? label(c.k);
	// Filterable columns show plain text: text-kind, unmasked, not
	// synthesized, with a string value among the rows seen so far (server
	// tables sample the loaded pages).
	let sample = $derived.by(() => {
		if (!fetchRows) return all;
		ver;
		return [...pages.values()].flatMap((p) => p.rows);
	});
	const canFilter = (c) =>
		!NOMASK.has(c.k) && !SYNTH.has(c.k) && kind(c.k) == null &&
		sample.some((r) => typeof r?.[c.k] === 'string');
	// Filterable labels and keys resolve to the column key; anything else
	// stays bare text, as typed.
	const byName = $derived.by(() => {
		const m = new Map();
		for (const c of columns) {
			if (!canFilter(c)) continue;
			for (const nm of [colName(c), c.k])
				if (!m.has(nm.toLowerCase())) m.set(nm.toLowerCase(), c.k);
		}
		return m;
	});
	const nameOf = (k) => {
		const c = columns.find((x) => x.k === k);
		return c ? colName(c) : k;
	};
	const resolveCol = (nm) => byName.get(String(nm).toLowerCase()) ?? null;
	let pred = $derived(parseQ(qApplied, resolveCol));
	let hasQ = $derived(pred.bare.length > 0 || pred.cols.size > 0);
	let needles = $derived(pred.bare.map(fold).filter(Boolean));
	const isBlank = (v) => v == null || v === '' || (Array.isArray(v) && !v.length);
	const rowHit = (r) => {
		for (const b of needles) {
			const hit = columns.some((c) => {
				if (NOMASK.has(c.k)) return false;
				const raw = r?.[c.k];
				if (fold(cell(raw, c.k)).includes(b)) return true;
				const t = raw == null ? '' : Array.isArray(raw) ? raw.join(', ') : String(raw);
				return fold(t).includes(b);
			});
			if (!hit) return false;
		}
		for (const [k, vals] of pred.cols) {
			const txt = fold(cell(r?.[k], k));
			if (!vals.some((v) => fold(v) === txt || (fold(v) === '(blank)' && isBlank(r?.[k])))) return false;
		}
		return true;
	};
	let flat = $derived.by(() => (hasQ ? sorted.filter(rowHit) : sorted));
	// Grouping (banded): while unsorted, one tint band precedes each class
	// run, in rank-then-name order; sorting flattens back to chips. Bands
	// ride the uniform rowH — their few extra px per class only nudge the
	// scrollbar, never desync a row.
	let units = $derived.by(() => {
		if (!classOf || !banded || isSrv || sort.k) return null;
		const by = new Map();
		for (const r of flat) {
			const c = classOf(r);
			if (!by.has(c.k)) by.set(c.k, { c, rows: [] });
			by.get(c.k).rows.push(r);
		}
		const keys = [...by.keys()].sort(
			(a, b) => by.get(a).c.rank - by.get(b).c.rank || (a < b ? -1 : a > b ? 1 : 0)
		);
		return keys.flatMap((k) => [{ band: by.get(k).c, n: by.get(k).rows.length }, ...by.get(k).rows]);
	});
	let view = $derived(units ?? flat);

	// A changed search walks the list back to the top.
	$effect(() => {
		void qApplied;
		top = 0;
		if (box) box.scrollTop = 0;
	});

	// Highlight: mark case-folded, comma-stripped bare-term spans inside
	// the DISPLAYED text (column terms never paint marks); escaped first,
	// marked second.
	function hlText(t, needles) {
		const idx = [];
		for (let j = 0; j < t.length; j++) if (t[j] !== ',') idx.push(j);
		const fs = idx.map((j) => t[j].toLowerCase()).join('');
		const mark = new Array(t.length).fill(false);
		for (const needle of needles)
			for (let at = fs.indexOf(needle); at >= 0; at = fs.indexOf(needle, at + needle.length))
				for (let u = at; u < at + needle.length; u++) mark[idx[u]] = true;
		let html = '', prev = 0, open = -1;
		for (let j = 0; j < t.length; j++) {
			if (!mark[j]) continue;
			if (open < 0) {
				html += esc(t.slice(prev, j));
				open = j;
			}
			while (j + 1 < t.length && mark[j + 1]) j++;
			html += '<mark class="hl">' + esc(t.slice(open, j + 1)) + '</mark>';
			prev = j + 1;
			open = -1;
		}
		return html + esc(t.slice(prev));
	}
	const cellHtml = (c, v) =>
		needles.length && !NOMASK.has(c.k) ? hlText(cell(v, c.k), needles) : esc(cell(v, c.k));

	// Class chip: names the class on the first column whenever rows are
	// flat (a sorted or unbanded table); bands already carry the name.
	const chipOf = (row) => (classOf && !units ? classOf(row) : null);

	let start = $derived(rowH ? Math.max(0, Math.floor(top / rowH) - OVERSCAN) : 0);
	let psize = $derived((rowH ? Math.ceil(boxH / rowH) : 40) + 2 * OVERSCAN);
	let padTop = $derived(start * rowH);
	let padBottom = $derived(Math.max(0, effLen - start - shown.length) * rowH);

	// --- server mode: fetchRows pages one heavy card from /api/…/rows ---
	const isSrv = $derived(!!fetchRows);
	// A day pick matches nothing server-side either: render empty, fetch nothing.
	const dayEmpty = $derived(isSrv && dayOnly(win));
	const wFrom = $derived(win?.from ?? ''), wTo = $derived(win?.to ?? '');
	// The wire form of the box: column terms carry column keys; fetchFor
	// maps the keys to stored paths (rows.js ROWS_LAW).
	const wireQ = $derived(formatQ(pred));
	const sig = $derived(`${sort.k}|${sort.dir}|${wireQ}|${wFrom}|${wTo}`);
	let total = $state(0);
	let matched = $state(0);
	let done = $state(false);
	let failed = $state('');
	let ver = $state(0); // bumped when a page lands (pages is a plain Map)
	let pages = new Map();
	let flying = new Map();
	let sigNow = '', gen = 0;
	let effLen = $derived(isSrv ? (hasQ ? matched : total) : view.length);
	const isEmpty = $derived(isSrv ? dayEmpty || (done && effLen === 0) : !all.length);

	const pageAt = (i) => {
		for (const { o, rows } of pages.values()) if (i >= o && i < o + rows.length) return rows[i - o];
		return null;
	};

	// A server card without explicit cols takes its header from the first
	// loaded row (document key order, same rule as the local rows[0] fallback).
	function srvKeys() {
		ver;
		if (!fetchRows) return [];
		const first = pageAt(0);
		return first && typeof first === 'object' ? Object.keys(first).map((k) => ({ k, label: label(k) })) : [];
	}

	async function loadPage(off, ps, key) {
		const g = gen;
		const fly = flying;
		fly.set(key, { o: off, n: ps });
		try {
			const r = await fetchRows({
				sort: sort.k, dir: sort.dir, q: wireQ,
				from: wFrom, to: wTo, offset: off, limit: ps
			});
			if (g !== gen) return; // a newer sort/filter superseded this
			pages.set(key, { o: off, rows: r.rows.slice(0, ps), end: r.rows.length < ps });
			// A short page is the true end of the list it pages: clamp the
			// filtered count, and the unfiltered total only when no q is
			// set (a filtered page ending early says nothing about it).
			let t = r.total,
				mt = r.matched;
			if (r.rows.length < ps) {
				mt = Math.min(mt, off + r.rows.length);
				if (!hasQ) t = Math.min(t, off + r.rows.length);
			}
			total = t;
			matched = mt;
		} catch (e) {
			if (g === gen) failed = String(e?.message ?? e);
		} finally {
			fly.delete(key);
			if (g === gen) {
				done = true;
				ver++;
			}
		}
	}

	// Every scroll/sort/filter/resize settles into ≤ two page-aligned
	// fetches; loaded/in-flight pages cover overlapping requests (a
	// settled page size never refetches page 0). Sort/filter changes clear
	// the cache and the gen guard.
	$effect(() => {
		if (!isSrv || dayEmpty) return;
		if (sig !== sigNow) {
			sigNow = sig;
			gen++;
			pages = new Map();
			flying = new Map();
			done = false;
			failed = '';
			total = count ?? 0;
			matched = 0;
			// Back to the top: the cache is gone and page 0 rediscovers
			// the total (a mid-scroll refetch would starve on the empty one).
			if (box) box.scrollTop = 0;
			top = 0;
		}
		void ver;
		const ps = psize;
		const o0 = Math.floor(start / ps) * ps;
		const need = start + psize > o0 + ps ? [o0, o0 + ps] : [o0];
		const covered = (off) => {
			const end = off + ps;
			for (const p of pages.values())
				if (p.o <= off && (p.end || end <= p.o + p.rows.length)) return true;
			for (const f of flying.values())
				if (f.o <= off && end <= f.o + f.n) return true;
			return false;
		};
		for (const off of need) {
			const key = off + '|' + ps;
			// Page 0 always loads (it discovers the total); later pages
			// only while the known length still covers their offset.
			if ((off === 0 || off < effLen) && !covered(off)) loadPage(off, ps, key);
		}
	});

	let shown = $derived.by(() => {
		if (!isSrv) return view.slice(start, start + psize);
		ver; // pages is plain; this read wires the re-render
		const out = [];
		for (let i = start; i < Math.min(start + psize, effLen); i++) out.push(pageAt(i));
		return out;
	});

	// The bar scale is the WHOLE table's max, not the window's, so bars
	// keep their honest share while the body scrolls (a server table
	// scales on the pages loaded so far). mid = the bar centres on 0:
	// the key can go negative or the data shows a negative.
	let maxes = $derived.by(() => {
		ver; // pages is plain; server scales re-read on a page landing
		const src = isSrv ? [...pages.values()].flatMap((p) => p.rows) : all;
		const m = {};
		for (const c of columns)
			if (c.bar || isAlloc(c.k)) {
				const vals = src.map((r) => Number(r[c.k]) || 0);
				m[c.k] = {
					max: Math.max(0, ...vals.map((v) => Math.abs(v))),
					mid: negable(c.k) || vals.some((v) => v < 0)
				};
			}
		return m;
	});

	// The pinned first column only earns its cast seam when there is
	// something scrolling under it.
	let box = $state(null);
	let hscroll = $state(false);
	const measure = () => {
		if (!box) return 0;
		const r = box.querySelector('tr[data-r]:not(.skl)');
		return r ? r.getBoundingClientRect().height : 0;
	};
	// Server rows arrive after mount, too late for the mount-time measure.
	$effect(() => {
		if (isSrv) {
			ver;
			rowH = measure() || rowH;
		}
	});
	$effect(() => {
		if (!box) return;
		const check = () => {
			hscroll = box.scrollWidth > box.clientWidth + 1;
			boxH = box.clientHeight;
			rowH = measure() || rowH;
		};
		check();
		const ro = new ResizeObserver(check);
		ro.observe(box);
		return () => ro.disconnect();
	});

	// Direct state writes: e.currentTarget is null inside a rAF callback,
	// and Svelte already batches state updates.
	function onscroll(e) {
		const b = e.currentTarget;
		top = b.scrollTop;
		boxH = b.clientHeight;
		rowH = measure() || rowH;
	}

	const cls = (c) => (c.right === false ? '' : 'r');
	// A previous figure dims only when its current pair-mate shares the table.
	let dimPrev = $derived(
		new Set(
			columns
				.filter((c) => {
					const p = prevOf(c.k);
					return p && columns.some((o) => o.k === p);
				})
				.map((c) => c.k)
		)
	);
	// Dim states: a printed zero reads one step down (a value that rounds
	// to zero is zero for the reader); n/a reads furthest back.
	const zeroTxt = (t) => /^0(\.0+)?%?$/.test(t.replace(/,/g, ''));
	const dimCls = (c, v) => {
		const t = cell(v, c.k);
		if (t === 'n/a') return ' dim-na';
		if (typeof v === 'number' && zeroTxt(t)) return ' dim-zero';
		if (dimPrev.has(c.k)) return ' dim-prev';
		return '';
	};
	const num = (v) => Number(v) || 0;
	const plural = (v) => `${v} row${v === 1 ? '' : 's'}`;
	const barTxt = $derived.by(() => {
		if (failed) return failed;
		if (!isSrv) return hasQ ? `${flat.length} of ${plural(all.length)} matched` : plural(all.length);
		if (!done && total === 0) return count != null ? plural(count) : '…';
		return hasQ ? `${matched} of ${plural(total)} matched` : plural(total);
	});
	// The head prints the count (and any fetch failure) for this table.
	$effect(() => {
		if (wired) head.count = isEmpty ? '' : barTxt;
	});

	// Column filter menu: a checklist of the column's distinct values that
	// writes col:"value" terms into the card-head box. The box stays the
	// only filter state; reopening derives the checks from the box.
	let menu = $state(null); // { k, left, top, up }
	let menuEl = $state(null);
	let mq = $state('');
	let mvals = $state(null); // server reply { k, values, distinct }
	let mgen = 0;
	let mtimer = 0;
	const checks = $derived(new Set((menu ? (pred.cols.get(menu.k) ?? []) : []).map(fold)));
	const localVals = $derived.by(() => {
		if (!menu || isSrv) return [];
		const m = new Map();
		for (const r of all) {
			const txt = cell(r?.[menu.k], menu.k);
			const key = fold(txt);
			if (!m.has(key)) m.set(key, { v: txt, n: 0 });
			m.get(key).n++;
		}
		return [...m.values()].sort(
			(a, b) =>
				b.n - a.n ||
				(fold(a.v) < fold(b.v) ? -1 : fold(a.v) > fold(b.v) ? 1 : a.v < b.v ? -1 : a.v > b.v ? 1 : 0)
		);
	});
	const shownVals = $derived.by(() => {
		if (!menu) return [];
		if (isSrv) return mvals?.k === menu.k ? mvals.values : null;
		const f = fold(mq);
		return f ? localVals.filter((v) => fold(v.v).includes(f)) : localVals;
	});
	const distinctN = $derived(
		!menu ? 0 : isSrv ? (mvals?.k === menu.k ? mvals.distinct : 0) : localVals.length
	);
	function loadVals(k, text) {
		if (!fetchRows?.values) return;
		const g = ++mgen;
		fetchRows
			.values(k, text, wFrom, wTo)
			.then((r) => {
				if (g === mgen && menu?.k === k) mvals = { k, values: r?.values ?? [], distinct: r?.distinct ?? 0 };
			})
			.catch(() => {
				if (g === mgen && menu?.k === k) mvals = { k, values: [], distinct: 0 };
			});
	}
	function setmq(v) {
		mq = v;
		if (!isSrv || !menu) return;
		clearTimeout(mtimer);
		const k = menu.k;
		mtimer = setTimeout(() => loadVals(k, mq), 200);
	}
	function openMenu(c, ev) {
		if (menu?.k === c.k) {
			menu = null;
			return;
		}
		const r = ev.currentTarget.getBoundingClientRect();
		const up = innerHeight - r.bottom < 300 && r.top > 300;
		menu = {
			k: c.k,
			left: Math.max(8, Math.min(r.left, innerWidth - 268)),
			top: r.bottom + 6,
			up: up ? innerHeight - r.top + 6 : null
		};
		mq = '';
		mvals = null;
		if (isSrv) loadVals(c.k, '');
	}
	function editCol(k, upd) {
		const p = parseQ(head?.q ?? '', resolveCol);
		const next = upd([...(p.cols.get(k) ?? [])]);
		if (next.length) p.cols.set(k, next);
		else p.cols.delete(k);
		setq(formatQ(p, nameOf));
	}
	const toggleVal = (v) =>
		editCol(menu.k, (cur) => {
			const at = cur.findIndex((x) => fold(x) === fold(v));
			return at >= 0 ? cur.filter((_, i) => i !== at) : [...cur, v];
		});
	const selectAll = () =>
		editCol(menu.k, (cur) => {
			const out = [...cur];
			for (const v of shownVals ?? [])
				if (!out.some((x) => fold(x) === fold(v.v))) out.push(v.v);
			return out;
		});
	const clearCol = () => editCol(menu.k, () => []);
	$effect(() => {
		if (!menu) return;
		const away = (e) => {
			if (menuEl?.contains(e.target) || e.target?.closest?.('.fbtn')) return;
			menu = null;
		};
		const key = (e) => {
			if (e.key === 'Escape') menu = null;
		};
		const scroll = (e) => {
			if (!menuEl?.contains(e.target)) menu = null;
		};
		window.addEventListener('pointerdown', away, true);
		window.addEventListener('keydown', key);
		window.addEventListener('scroll', scroll, true);
		return () => {
			window.removeEventListener('pointerdown', away, true);
			window.removeEventListener('keydown', key);
			window.removeEventListener('scroll', scroll, true);
		};
	});
</script>

{#if isEmpty}
	<div class="sub">no data in this statement set</div>
{:else}
	<div class="tbody{cap ? ' cap' : ''}{hscroll ? ' x' : ''}" bind:this={box} onscroll={onscroll}>
		<table>
			<thead>
				<tr>
					{#each columns as c}
						<th
							class={cls(c)}
							aria-sort={sort.k === c.k ? (sort.dir === 'asc' ? 'ascending' : 'descending') : undefined}
						>
							<button
								class="sortbtn{sort.k === c.k ? ' on' : ''}"
								onclick={() => clickSort(c)}
							>
								{#if c.unit}<Seal kind={c.unit} size="sm" />{/if}{c.label ?? label(c.k)}<span class="car" aria-hidden="true"
									>{sort.k === c.k ? (sort.dir === 'asc' ? '▲' : '▼') : '↕'}</span
								>
							</button>
							{#if wired && canFilter(c)}
								<button
									class="fbtn{(pred.cols.get(c.k) ?? []).length ? ' on' : ''}"
									aria-label={`Filter ${colName(c)}`}
									aria-expanded={menu?.k === c.k}
									onclick={(ev) => openMenu(c, ev)}
								>
									<svg viewBox="0 0 24 24" aria-hidden="true"
										><path d="M22 3H2l8 9.46V19l4 2v-8.54L22 3z" /></svg
									>
								</button>
							{/if}
						</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#if padTop > 0}
					<tr class="vsp" aria-hidden="true" style="height:{padTop}px">
						<td colspan={columns.length}></td>
					</tr>
				{/if}
				{#each shown as item, i (start + i)}
					{#if item?.band}
						<tr class="cband" style={`--cls:${item.band.ink}`}>
							<td colspan={columns.length}>{item.band.band}<span class="ccnt">{item.n}</span></td>
						</tr>
					{:else if item == null}
						<tr data-r class="skl" style={rowH ? `height:${rowH}px` : undefined}>
							<td colspan={columns.length}></td>
						</tr>
					{:else}
						<tr data-r>
							{#each columns as c, ci}
								<td class={cls(c) + dimCls(c, item[c.k])}>
									{#if c.bar || isAlloc(c.k)}
										{#if item[c.k] == null}
											{@html cellHtml(c, item[c.k])}
										{:else}
											{@const v = num(item[c.k])}
											{@const sc = maxes[c.k] || { max: 0, mid: true }}
											<span
												class="dv{sc.mid ? '' : ' one'}"
												title="share of NAV"
												role="img"
												aria-label="{v} of max {sc.max}"
											><span
													class="dvfill {v < 0 ? 'neg' : 'pos'}"
													style="width:{sc.max
														? ((sc.mid ? 50 : 100) * Math.abs(v)) / sc.max
														: 0}%"></span></span
												><span>{@html cellHtml(c, v)}</span>
										{/if}
									{:else if c.sign || isPnl(c.k)}
										{@const s = signOf(cell(item[c.k], c.k))}
										{#if s.mark}<span class="sg {s.cls}">{s.mark}</span
											>{/if}
										{@html cellHtml(c, item[c.k])}
									{:else}
										{@html cellHtml(c, item[c.k])}
										{#if ci === 0 && chipOf(item)?.k}<span
												class="cflag"
												style={`--cls:${chipOf(item).ink}`}>{chipOf(item).chip}</span
											>{/if}
									{/if}
								</td>
							{/each}
						</tr>
					{/if}
				{/each}
				{#if padBottom > 0}
					<tr class="vsp" aria-hidden="true" style="height:{padBottom}px">
						<td colspan={columns.length}></td>
					</tr>
				{/if}
			</tbody>
			{#if foot}
				<tfoot>
					<tr>
						{#each columns as c, i}
							{@const fv = cell(foot[i], c.k)}
							{@const s = signOf(fv)}
							<td class={cls(c) + dimCls(c, foot[i])
								}>{#if (c.sign || isPnl(c.k)) && s.mark}<span class="sg {s.cls}">{s.mark}</span
									>{/if}{fv}</td
							>
						{/each}
					</tr>
				</tfoot>
			{/if}
		</table>
	</div>
	{#if menu}
		<div
			class="fmenu"
			bind:this={menuEl}
			role="group"
			aria-label={`Filter ${nameOf(menu.k)} values`}
			style={menu.up != null
				? `left:${menu.left}px; bottom:${menu.up}px`
				: `left:${menu.left}px; top:${menu.top}px`}
		>
			<input
				class="fq"
				type="text"
				placeholder="search values"
				aria-label="Search values"
				value={mq}
				oninput={(e) => setmq(e.currentTarget.value)}
			/>
			<div class="fact">
				<button type="button" onclick={selectAll}>Select all</button>
				<button type="button" onclick={clearCol}>Clear</button>
				{#if shownVals && distinctN > shownVals.length}
					<span>{shownVals.length} of {distinctN}</span>
				{/if}
			</div>
			<div class="flist">
				{#if shownVals == null}
					<div class="fe">loading…</div>
				{:else}
					{#each shownVals as v (fold(v.v))}
						<label class="fv">
							<input
								type="checkbox"
								checked={checks.has(fold(v.v))}
								onchange={() => toggleVal(v.v)}
							/>
							<span class="fvt" title={v.v}>{v.v}</span><span class="fvn">{v.n}</span>
						</label>
					{:else}
						<div class="fe">no values</div>
					{/each}
				{/if}
			</div>
		</div>
	{/if}
{/if}
