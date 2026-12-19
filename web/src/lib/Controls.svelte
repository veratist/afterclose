<script>
	// Page-head controls. A toggles html[data-scale=lg] (--scale 18px).
	import { privacy, togglePrivacy } from './privacy.svelte.js';
	// Theme cycles System → Sand → Hearth, following the Herald theme switcher
	// convention: the glyph follows the mode (half-filled circle = follows the
	// system, sun/moon = forced); System clears the stored pref, so an unset
	// preference means System. html[data-theme] carries the resolved dark/light
	// the token CSS keys on; System re-resolves live on OS flips.
	const mq = matchMedia('(prefers-color-scheme: light)');
	const read = () => {
		try { const v = localStorage.getItem('afterclose.theme'); return v === 'light' || v === 'dark' ? v : 'auto'; }
		catch { return 'auto'; }
	};

	let large = $state(document.documentElement.getAttribute('data-scale') === 'lg');
	let mode = $state(read());
	// mq.matches is not reactive state: apply() must read it at call time,
	// never through a $derived (which would cache across OS flips).
	function apply() {
		document.documentElement.setAttribute('data-theme',
			mode === 'auto' ? (mq.matches ? 'light' : 'dark') : mode);
	}

	function scale() {
		large = !large;
		document.documentElement.setAttribute('data-scale', large ? 'lg' : '');
		try { localStorage.setItem('afterclose.scale', large ? 'lg' : 'regular'); } catch {}
	}
	function theme() {
		mode = mode === 'auto' ? 'light' : mode === 'light' ? 'dark' : 'auto';
		try {
			if (mode === 'auto') localStorage.removeItem('afterclose.theme');
			else localStorage.setItem('afterclose.theme', mode);
		} catch {}
		apply();
	}

	// Keep html[data-theme] in step with the OS while the mode is system.
	$effect(() => {
		apply();
		if (mode !== 'auto') return;
		const on = () => apply();
		mq.addEventListener('change', on);
		return () => mq.removeEventListener('change', on);
	});

	const LABEL = { auto: 'System', light: 'Sand', dark: 'Hearth' };
	const PRESSED = { dark: 'true', light: 'false', auto: 'mixed' };
</script>

<button class="icobtn" aria-pressed={String(large)} aria-label="Text size: {large ? 'large' : 'regular'}" onclick={scale}>
	<span class="aGlyph" aria-hidden="true">A</span>
</button>
<button class="icobtn" aria-pressed={PRESSED[mode]} aria-label="Theme: {LABEL[mode]}" title="Theme: {LABEL[mode]} — System follows the system; cycles System → Sand → Hearth" onclick={theme}>
	{#if mode === 'dark'}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"></path></svg>
	{:else if mode === 'light'}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"></circle><path d="M12 2v2"></path><path d="M12 20v2"></path><path d="m4.93 4.93 1.41 1.41"></path><path d="m17.66 17.66 1.41 1.41"></path><path d="M2 12h2"></path><path d="M20 12h2"></path><path d="m6.34 17.66-1.41 1.41"></path><path d="m19.07 4.93-1.41 1.41"></path></svg>
	{:else}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M2.25 12q-.001-1.86.684-3.59.743-1.878 2.171-3.306Q6.532 3.675 8.41 2.932q1.73-.685 3.59-.685 1.86 0 3.59.685 1.878.743 3.305 2.172 1.428 1.428 2.171 3.306.685 1.73.684 3.59.001 1.86-.684 3.59-.743 1.878-2.171 3.306-1.427 1.429-3.305 2.172-1.73.685-3.59.685-1.86 0-3.59-.685-1.878-.743-3.305-2.172-1.428-1.428-2.171-3.306-.685-1.73-.684-3.59Zm1.5 0q-.001 1.574.578 3.038.629 1.589 1.837 2.798 1.209 1.208 2.798 1.838 1.463.579 3.037.579 1.574 0 3.037-.579 1.589-.63 2.798-1.838 1.208-1.209 1.837-2.798.579-1.464.578-3.038.001-1.574-.578-3.038-.629-1.589-1.837-2.798-1.209-1.208-2.798-1.838-1.463-.579-3.037-.579-1.574 0-3.037.579-1.589.63-2.798 1.838-1.208 1.209-1.837 2.798Q3.749 10.426 3.75 12Zm9.107-5.938q1.035.149 1.958.64.988.525 1.72 1.371.732.845 1.11 1.897.354.984.354 2.03 0 1.046-.354 2.03-.378 1.052-1.11 1.897-.732 .846-1.72 1.371-.923.491-1.958.64a.746.746 0 0 1-.857-.742V6.804a.75.75 0 0 1 .857-.742Z"></path></svg>
	{/if}
</button>
<!-- Eye button: visible <-> privacy mode (account numbers asterisked).
     Glyph follows the mode like the theme button; state in $lib/privacy.svelte.js. -->
<button class="icobtn" aria-pressed={String(privacy.on)} aria-label="Privacy mode: {privacy.on ? 'on' : 'off'}" title="Privacy mode — hides account numbers behind asterisks; click to toggle" onclick={togglePrivacy}>
	{#if privacy.on}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.8 10.8 0 0 1-1.444 2.49"></path><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"></path><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"></path><path d="m2 2 20 20"></path></svg>
	{:else}
		<svg class="i" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"></path><circle cx="12" cy="12" r="3"></circle></svg>
	{/if}
</button>
