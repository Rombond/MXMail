<script lang="ts">
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import { t } from '$lib/i18n/index.svelte';
	import { generatePassword } from '$lib/password';

	let { label, value = $bindable(), required = true }: { label: string; value: string; required?: boolean } = $props();
	const id = $props.id();
	let visible = $state(false);

	function generate() {
		value = generatePassword();
		visible = true; // it has to be copied somewhere
	}
</script>

<div class="grid gap-1.5 text-sm">
	<label for={id}>{label}</label>
	<div class="flex gap-2">
		<Input {id} type={visible ? 'text' : 'password'} {required} minlength={10} maxlength={72} autocomplete="new-password" aria-describedby="{id}-help" bind:value />
		<Button type="button" variant="outline" onclick={generate}>{t('common.generate')}</Button>
	</div>
	<p id="{id}-help" class="text-xs text-muted-foreground">{t('box.password_help')}</p>
</div>
