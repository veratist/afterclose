import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [sveltekit()],
	server: {
		host: '0.0.0.0',
		port: 8171,
		strictPort: true,
		allowedHosts: true, // dev box is reached by machine name; allow any host
		proxy: {
			// dev2 backend under air (web/package.json dev:go)
			'/api': 'http://127.0.0.1:8172'
		}
	}
});
