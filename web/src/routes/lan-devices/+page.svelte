<script lang="ts">
	import { onMount } from 'svelte';
	import Network from '@lucide/svelte/icons/network';
	import Plus from '@lucide/svelte/icons/plus';
	import { getLANDevices, saveLANDevice, removeLANDevice } from '#lib/api/client.js';
	import type { DeviceKind, LANDevice } from '#lib/api/types.js';
	import { deviceKinds, kindLabel } from '#lib/device.js';
	import Button from '#lib/ui/Button.svelte';
	import Card from '#lib/ui/Card.svelte';
	import Dialog from '#lib/ui/Dialog.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Field from '#lib/ui/Field.svelte';
	import Input from '#lib/ui/Input.svelte';
	import PageHeader from '#lib/ui/PageHeader.svelte';
	import Select from '#lib/ui/Select.svelte';

	let devices = $state<LANDevice[]>([]);
	let loading = $state(true);
	let failed = $state(false);
	let open = $state(false);
	let busy = $state(false);
	let selected = $state<LANDevice>();
	let removing = $state(false);
	let name = $state('');
	let address = $state('');
	let kind = $state<DeviceKind>('other');
	let problem = $state('');

	async function refresh() {
		loading = true;
		failed = false;
		try {
			devices = await getLANDevices();
		} catch {
			devices = [];
			failed = true;
		} finally {
			loading = false;
		}
	}
	onMount(() => {
		void refresh();
	});

	function show(device?: LANDevice, remove = false) {
		selected = device;
		removing = remove;
		name = device?.name ?? '';
		address = device?.address ?? '';
		kind = device?.kind ?? 'other';
		problem = '';
		open = true;
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		busy = true;
		problem = '';
		try {
			if (removing && selected) {
				await removeLANDevice(selected.id);
			} else {
				await saveLANDevice(selected?.id, { name: name.trim(), address: address.trim(), kind });
			}
			open = false;
			await refresh();
		} catch (error) {
			problem = error instanceof Error ? error.message : 'Could not save the change.';
		} finally {
			busy = false;
		}
	}
</script>

<PageHeader
	title="LAN Devices"
	description="Manually registered devices. Bield does not check connectivity."
>
	{#snippet actions()}
		<Button variant="primary" disabled={busy || loading || failed} onclick={() => show()}>
			{#snippet icon()}<Plus class="size-3.5" />{/snippet}
			Add device
		</Button>
	{/snippet}
</PageHeader>

<Card>
	{#if loading}
		<p class="p-4 text-sm text-fg-muted" role="status">Loading LAN devices…</p>
	{:else if failed}
		<EmptyState title="Couldn't load LAN devices">
			<Button onclick={refresh}>Try again</Button>
		</EmptyState>
	{:else if !devices.length}
		<EmptyState title="No LAN devices yet" icon={Network}>
			Add a device using its name and private IPv4 address.
		</EmptyState>
	{:else}
		<ul class="divide-y divide-line">
			{#each devices as device (device.id)}
				<li class="flex flex-wrap items-center gap-3 px-4 py-3">
					<div class="min-w-0 flex-1 basis-48">
						<p class="text-sm font-medium wrap-anywhere text-fg">{device.name}</p>
						<p class="text-[13px] text-fg-muted">
							<span class="font-mono">{device.address}</span> · {kindLabel(device.kind)}
						</p>
					</div>
					<div class="flex gap-2">
						<Button disabled={busy} onclick={() => show(device)}>Edit</Button>
						<Button variant="ghost" disabled={busy} onclick={() => show(device, true)}>
							Remove
						</Button>
					</div>
				</li>
			{/each}
		</ul>
	{/if}
</Card>

<Dialog
	bind:open
	title={removing ? 'Remove LAN device?' : selected ? 'Edit LAN device' : 'Add LAN device'}
>
	<form id="lan-device" class="space-y-4" onsubmit={submit} autocomplete="off">
		{#if removing}
			<p class="text-sm wrap-anywhere text-fg-muted">
				Remove <strong>{name}</strong> ({address}) from the inventory? The device itself will be
				unaffected.
			</p>
		{:else}
			<Field label="Device name"><Input required bind:value={name} disabled={busy} /></Field>
			<Field
				label="Private IPv4 address"
				hint="Use a single private address without a port or subnet prefix."
			>
				<Input required bind:value={address} disabled={busy} spellcheck={false} />
			</Field>
			<Field label="Device type">
				<Select bind:value={kind} disabled={busy}>
					{#each deviceKinds as k (k)}<option value={k}>{kindLabel(k)}</option>{/each}
				</Select>
			</Field>
		{/if}
		{#if problem}<p role="alert" class="text-sm text-red-fg">{problem}</p>{/if}
	</form>
	{#snippet footer()}
		<Button variant="ghost" disabled={busy} onclick={() => (open = false)}>Cancel</Button>
		<Button
			variant={removing ? 'danger' : 'primary'}
			type="submit"
			form="lan-device"
			loading={busy}
			disabled={!removing && (!name.trim() || !address.trim())}
		>
			{removing ? 'Remove' : selected ? 'Save changes' : 'Add device'}
		</Button>
	{/snippet}
</Dialog>
