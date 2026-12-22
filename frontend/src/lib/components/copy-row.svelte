<script lang="ts">
	import CopyIcon from '@lucide/svelte/icons/copy';
	import { Button } from '$lib/components/ui/button';
	import { t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	let { label, value }: { label: string; value: string } = $props();

	async function copy() {
		try {
			await navigator.clipboard.writeText(value); // only exists over HTTPS or on localhost
			toast.success(t('common.copied', { label }));
		} catch {
			toast.error(t('common.copy_failed'));
		}
	}
</script>

<div class="flex items-center gap-2 text-sm">
	<div class="min-w-0 flex-1">
		<dt class="text-muted-foreground">{label}</dt>
		<dd class="break-all select-all">{value}</dd>
	</div>
	<Button variant="ghost" size="icon" aria-label={t('common.copy', { label })} onclick={copy}><CopyIcon /></Button>
</div>
