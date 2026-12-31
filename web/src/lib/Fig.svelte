<script>
	// Figure atom: face, ink, mark and trailing unit carry the kind.
	// mode: bal (unsigned level) | flow (signed money) | rate (signed return) |
	// pct (unsigned percent) | count | name (a text, not a figure); null derives
	// from the field key. fmt formats a magnitude and defaults to cell().
	import { cell, signOf, figMode } from '$lib/fmt.js';
	let { v, k = '', mode = null, fmt = null, cls = '' } = $props();

	const F = (n) => (fmt ? fmt(n) : cell(n, k));
	const base = $derived('big' + (cls ? ' ' + cls : ''));
	const isnum = $derived(v != null && v !== '' && typeof v !== 'boolean' && !Number.isNaN(Number(v)));
	const m = $derived(isnum ? (mode ?? figMode(k, v)) : 'name');
	const num = $derived(typeof v === 'number' ? v : Number(v));
	const signed = $derived(m === 'flow' || m === 'rate' ? signOf(num, F) : null);
	const text = $derived(signed ? signed.text : m === 'name' ? null : F(num));
	const zero = $derived(text != null && /^0(\.0+)?(%|K|M|B)?$/.test(text));
</script>

{#if v == null || v === ''}
	<span class={base}>n/a</span>
{:else if m === 'name'}
	<span class={`${base} name`}>{cell(v, k)}</span>
{:else if signed}
	<span class={`${base} ${signed.mark ? (signed.cls === 'ok' ? 'pos' : 'neg') : 'zero'}`}
		>{#if signed.mark}<span class="mk">{signed.mark}</span>{/if}{signed.sign}{signed.text.replace(/%$/, '')}{#if /%$/.test(signed.text)}<span
				class="pu">%</span
			>{/if}</span
	>
{:else}
	<span class={`${base}${m === 'count' ? ' k-count' : ''}${zero ? ' zero' : ''}`}
		>{text.replace(/%$/, '')}{#if /%$/.test(text)}<span class="pu">%</span>{/if}</span
	>
{/if}
