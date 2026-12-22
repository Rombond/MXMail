<script lang="ts">
	import CopyRow from '$lib/components/copy-row.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Dialog from '$lib/components/ui/dialog';
	import type { Schemas } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';

	let {
		address,
		password = '',
		settings,
		onclose,
	}: {
		address: string;
		/** Only known right after a creation. */
		password?: string;
		settings: Schemas['ClientSettings'];
		onclose: () => void;
	} = $props();
</script>

<Dialog.Root open onOpenChange={(open) => !open && onclose()}>
	<Dialog.Content class="max-h-[90svh] overflow-y-auto">
		<Dialog.Header>
			<Dialog.Title>{t('client.title')}</Dialog.Title>
			<Dialog.Description>{password ? t('client.help_new') : t('client.help')}</Dialog.Description>
		</Dialog.Header>
		<dl class="grid gap-3">
			<CopyRow label={t('client.user')} value={address} />
			{#if password}<CopyRow label={t('common.password')} value={password} />{/if}
			<CopyRow label={t('client.host')} value={settings.host} />
			<CopyRow label={t('client.imap')} value={String(settings.imapPort)} />
			<CopyRow label={t('client.smtp')} value={String(settings.smtpPort)} />
		</dl>
		<Dialog.Footer><Button onclick={onclose}>{t('common.close')}</Button></Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
