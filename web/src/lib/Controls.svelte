<script>
	// Mockup page-head controls: A toggles html[data-scale=lg] (--scale 18px),
	// moon/sun toggles the Hearth/Sand token set. Both persist and are applied
	// pre-paint by the boot script in app.html.
	let large = $state(document.documentElement.getAttribute('data-scale') === 'lg');
	let dark = $state(document.documentElement.getAttribute('data-theme') !== 'light');

	function scale() {
		large = !large;
		document.documentElement.setAttribute('data-scale', large ? 'lg' : '');
		try { localStorage.setItem('tapehouse.scale', large ? 'lg' : 'regular'); } catch {}
	}
	function theme() {
		dark = !dark;
		document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
		try { localStorage.setItem('tapehouse.theme', dark ? 'dark' : 'light'); } catch {}
	}
</script>

<button class="icobtn" aria-pressed={String(large)} aria-label="Text size: {large ? 'large' : 'regular'}" onclick={scale}>
	<span class="aGlyph" aria-hidden="true">A</span>
</button>
<button class="icobtn" aria-pressed={String(dark)} aria-label="Theme: {dark ? 'Hearth' : 'Sand'}" onclick={theme}>
	{#if dark}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"></path></svg>
	{:else}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"></circle><path d="M12 2v2"></path><path d="M12 20v2"></path><path d="m4.93 4.93 1.41 1.41"></path><path d="m17.66 17.66 1.41 1.41"></path><path d="M2 12h2"></path><path d="M20 12h2"></path><path d="m6.34 17.66-1.41 1.41"></path><path d="m19.07 4.93-1.41 1.41"></path></svg>
	{/if}
</button>
