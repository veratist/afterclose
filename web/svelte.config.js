import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import adapter from '@sveltejs/adapter-static';

/** @type {import('@sveltejs/kit').Config} */
const config = {
	preprocess: vitePreprocess(),
	kit: {
		// Go embeds web/frontend_dist; fallback = SPA (API is /api/*).
		adapter: adapter({
			pages: 'frontend_dist',
			assets: 'frontend_dist',
			fallback: 'index.html'
		})
	}
};

export default config;
