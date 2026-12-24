import { i18n } from '$lib/i18n/index.svelte';

// Client-only SPA: all data depends on cookies/tokens only available in the browser.
export const ssr = false;

// The texts are ready before anything shows.
export const load = () => i18n.init();
