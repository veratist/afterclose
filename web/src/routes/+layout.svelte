<script>
	import '../app.css';
	import { page } from '$app/state';

	// Rail shell: brand + primary nav; job pages add their own tab bar.
	let { children } = $props();
</script>

<div class="shell">
	<aside class="rail">
		<div class="mark"><a href="/">Tapehouse</a></div>
		<nav class="nav">
			<a href="/" aria-current={page.url.pathname === '/' ? 'true' : undefined}>Statements</a>
		</nav>
		<div class="railfoot">
			<span class="sub">IBKR CSV → reports, locally</span>
		</div>
	</aside>
	<main>
		{@render children()}
	</main>
</div>

<style>
	/* .shell/.rail/.mark/.nav come from app.css (design tokens). */
	main {
		padding-top: 22px;
	}
	.mark a {
		color: var(--text-1);
		text-decoration: none;
	}
	.rail .nav a {
		display: flex;
		gap: 9px;
		align-items: center;
		padding: 9px 12px;
		margin: 1px 0;
		border-radius: 8px;
		color: var(--text-2);
		text-decoration: none;
		font-size: 0.94rem;
	}
	.rail .nav a:hover {
		background-color: var(--hov);
		color: var(--text-1);
	}
	.rail .nav a[aria-current] {
		background-color: var(--panel);
		color: var(--text-1);
		font-weight: 650;
	}
	.railfoot {
		margin-top: auto;
		padding: 14px 20px 18px;
		border-top: 1px solid var(--edge);
		font-size: 0.84rem;
	}
</style>
