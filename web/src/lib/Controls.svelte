<script>
	// Page-head controls. A toggles html[data-scale=lg] (--scale 18px).
	// Theme cycles Hearth(dark) → Sand(light) → System(follows the OS), stored
	// as a pref; html[data-theme] always carries the resolved dark/light the
	// token CSS keys on. System re-resolves live on prefers-color-scheme change.
	const mq = matchMedia('(prefers-color-scheme: light)');
	const read = () => {
		try { const v = localStorage.getItem('tapehouse.theme'); return v === 'light' || v === 'system' ? v : 'dark'; }
		catch { return 'dark'; }
	};

	let large = $state(document.documentElement.getAttribute('data-scale') === 'lg');
	let pref = $state(read());
	// mq.matches is not reactive state: resolve() must read it at call time,
	// never through a $derived (which would cache across OS flips).
	const resolve = () => pref === 'system' ? (mq.matches ? 'light' : 'dark') : pref;

	function scale() {
		large = !large;
		document.documentElement.setAttribute('data-scale', large ? 'lg' : '');
		try { localStorage.setItem('tapehouse.scale', large ? 'lg' : 'regular'); } catch {}
	}
	function theme() {
		pref = pref === 'dark' ? 'light' : pref === 'light' ? 'system' : 'dark';
		try { localStorage.setItem('tapehouse.theme', pref); } catch {}
		apply();
	}
	function apply() {
		document.documentElement.setAttribute('data-theme', resolve());
	}

	// Keep html[data-theme] in step with the OS while the pref is system.
	$effect(() => {
		apply();
		if (pref !== 'system') return;
		const on = () => apply();
		mq.addEventListener('change', on);
		return () => mq.removeEventListener('change', on);
	});

	const LABEL = { dark: 'Hearth', light: 'Sand', system: 'System' };
	const PRESSED = { dark: 'true', light: 'false', system: 'mixed' };
</script>

<button class="icobtn" aria-pressed={String(large)} aria-label="Text size: {large ? 'large' : 'regular'}" onclick={scale}>
	<span class="aGlyph" aria-hidden="true">A</span>
</button>
<button class="icobtn" aria-pressed={PRESSED[pref]} aria-label="Theme: {LABEL[pref]}" onclick={theme}>
	{#if pref === 'dark'}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"></path></svg>
	{:else if pref === 'light'}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"></circle><path d="M12 2v2"></path><path d="M12 20v2"></path><path d="m4.93 4.93 1.41 1.41"></path><path d="m17.66 17.66 1.41 1.41"></path><path d="M2 12h2"></path><path d="M20 12h2"></path><path d="m6.34 17.66-1.41 1.41"></path><path d="m19.07 4.93-1.41 1.41"></path></svg>
	{:else}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="20" height="14" x="2" y="3" rx="2"></rect><line x1="8" x2="16" y1="21" y2="21"></line><line x1="12" y1="17" x2="12" y2="21"></line></svg>
	{/if}
</button>
