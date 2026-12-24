<script lang="ts">
	import MailIcon from '@lucide/svelte/icons/mail';
	import LanguageMenu from '$lib/components/language-menu.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { errorText } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';
	import { session } from '$lib/session.svelte';

	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			await session.login(password);
		} catch (err) {
			error = errorText(err);
		} finally {
			busy = false;
		}
	}
</script>

<main class="flex min-h-svh items-center justify-center px-4">
	<div class="absolute top-3 right-3"><LanguageMenu /></div>
	<form class="grid w-full max-w-xs gap-4" onsubmit={submit}>
		<h1 class="flex items-center gap-2 text-xl font-semibold"><MailIcon class="size-6" /> MXMail</h1>
		<label class="grid gap-1.5 text-sm">
			{t('login.title')}
			<Input type="password" autocomplete="current-password" required bind:value={password} aria-invalid={!!error} />
		</label>
		{#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
		<Button type="submit" disabled={busy}>{t('login.submit')}</Button>
	</form>
</main>
