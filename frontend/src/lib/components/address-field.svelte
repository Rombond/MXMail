<script lang="ts">
	import { Input } from '$lib/components/ui/input';
	import SimpleSelect from '$lib/components/ui/simple-select.svelte';
	import { t } from '$lib/i18n/index.svelte';

	let { domains, local = $bindable(), domain = $bindable() }: { domains: string[]; local: string; domain: string } = $props();
</script>

<div class="grid gap-1.5 text-sm">
	<label for="local-part">{t('common.address')}</label>
	<div class="flex items-center gap-2">
		<Input id="local-part" required autocomplete="off" autocapitalize="none" spellcheck={false} maxlength={64} bind:value={local} />
		<span class="text-muted-foreground">@</span>
		{#if domains.length > 1}
			<SimpleSelect label={t('common.domain')} value={domain} options={domains.map((d) => ({ value: d, label: d }))} onchange={(d) => (domain = d)} />
		{:else}
			<span>{domain}</span>
		{/if}
	</div>
</div>
