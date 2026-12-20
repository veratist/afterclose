<script>
	// Instruments picker in the page tools: a checklist popover grouped by
	// instrument type. Selection is lifted through
	// onpick; the page owns the ?syms= / localStorage law.
	import Icon from './Icon.svelte';

	let { items = [], picked = [], onpick = () => {} } = $props();
	let open = $state(false);

	const groups = $derived.by(() => {
		const g = new Map();
		for (const it of items) {
			const kind = it.instrument || 'Other';
			if (!g.has(kind)) g.set(kind, []);
			g.get(kind).push(it);
		}
		return [...g].sort((a, b) => a[0].localeCompare(b[0]));
	});

	function toggle(sym) {
		onpick(picked.includes(sym) ? picked.filter((s) => s !== sym) : [...picked, sym]);
	}

	$effect(() => {
		if (!open) return;
		const away = (e) => {
			if (!e.target?.closest?.('.pickwrap')) open = false;
		};
		document.addEventListener('click', away);
		return () => document.removeEventListener('click', away);
	});
</script>

<div class="pickwrap">
	<button class="ctl" aria-expanded={open} onclick={(e) => { e.stopPropagation(); open = !open; }}>
		<Icon name="instruments"/> Instruments
		{#if picked.length}<i class="pcnt">{picked.length}</i>{/if}
	</button>
	{#if open}
		<div class="pop">
			<div class="poplist">
				{#each groups as [kind, rows] (kind)}
					<div class="pg">{kind}</div>
					{#each rows as it (it.sym)}
						<label class="pi">
							<input type="checkbox" checked={picked.includes(it.sym)} onchange={() => toggle(it.sym)}/>
							{it.sym}
						</label>
					{/each}
				{/each}
				{#if !groups.length}<div class="pg">No instruments in this report.</div>{/if}
			</div>
			<div class="popfoot">
				<span>{picked.length} selected</span>
				<button class="ctl tiny" onclick={() => (open = false)}>Done</button>
			</div>
		</div>
	{/if}
</div>

<style>
	.pickwrap{ position:relative; }
	.pcnt{ display:inline-flex; justify-content:center; min-width:18px; padding:0 4px;
		border-radius:9px; background:var(--inset); font-size:.78rem; font-style:normal; }
	/* Card face lives in app.css (shared with .term .tip / .chart-tip);
	   this rule carries geometry and the lifted shadow only. */
	.pop{ right:0; top:calc(100% + 8px); z-index:30; width:230px;
		box-shadow:0 14px 24px -12px var(--bleed, rgba(0,0,0,.9)), inset 0 1px 0 var(--rule); }
	.pop::before{ content:""; position:absolute; top:-6px; right:16px; width:11px; height:11px;
		background:var(--panel); border-left:1px solid var(--edge); border-top:1px solid var(--edge);
		transform:rotate(45deg); }
	.poplist{ max-height:300px; overflow:auto; }
	.pop .pg{ font-family:var(--flab); font-size:.78rem; font-weight:650; text-transform:uppercase;
		letter-spacing:.05em; color:var(--text-3); padding:8px 8px 3px; }
	.pop .pi{ display:flex; gap:8px; align-items:center; padding:5px 8px; border-radius:5px;
		font-size:.92rem; cursor:pointer; }
	.pop .pi:hover{ background:var(--groove); }
	.popfoot{ display:flex; justify-content:space-between; align-items:center; padding:8px 10px;
		border-top:1px solid var(--carve); font-size:.84rem; color:var(--text-2); }
	.popfoot :global(.ctl.tiny){ height:26px; min-height:26px; font-size:.8rem; padding:0 10px; }
</style>
