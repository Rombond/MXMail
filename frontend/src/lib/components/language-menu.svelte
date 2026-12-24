<script lang="ts">
	import LanguagesIcon from '@lucide/svelte/icons/languages';
	import { Button } from '$lib/components/ui/button';
	import * as Menu from '$lib/components/ui/dropdown-menu';
	import { errorText } from '$lib/api/client';
	import { i18n, LOCALES, t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	const choose = (code: string) => i18n.set(code).catch((e) => toast.error(errorText(e)));
</script>

<Menu.Root>
	<Menu.Trigger>
		{#snippet child({ props })}
			<Button {...props} variant="ghost" size="icon" title={t('nav.language')} aria-label={t('nav.language')}><LanguagesIcon /></Button>
		{/snippet}
	</Menu.Trigger>
	<Menu.Content align="end" class="w-48">
		<Menu.RadioGroup value={i18n.locale} onValueChange={choose}>
			{#each LOCALES as l (l.code)}<Menu.RadioItem value={l.code} lang={l.code}>{l.name}</Menu.RadioItem>{/each}
		</Menu.RadioGroup>
	</Menu.Content>
</Menu.Root>
