<script lang="ts">
  import Icon from './Icon.svelte';
  import { datePattern, timePattern, timeWithSecondsPattern, formatDate, localDay, localDateTime, parseLocalDateTime, whenShort } from './model';

  let { label, kind, value = $bindable(''), required = false, disabled = false, onTimeChange }: {
    label: string;
    kind: 'date' | 'time' | 'datetime-local';
    value?: string;
    required?: boolean;
    disabled?: boolean;
    onTimeChange?: (timestamp: number) => void;
  } = $props();

  const id = $props.id();
  const hasPicker = typeof HTMLInputElement !== 'undefined' && 'showPicker' in HTMLInputElement.prototype;
  const format = $derived(kind === 'date' ? 'DD.MM.YYYY' : kind === 'time' ? 'HH:MM' : 'DD.MM.YYYY HH:MM:SS');
  const pattern = $derived(kind === 'date' ? datePattern : kind === 'time' ? timePattern : datePattern + ' ' + timeWithSecondsPattern);
  let input: HTMLInputElement;
  let picker = $state<HTMLInputElement>();

  function timestamp(text: string) {
    const [day, time, extra] = text.split(' ');
    if (extra !== undefined || (kind === 'datetime-local' && !time)) return NaN;
    return parseLocalDateTime(day, time ?? '00:00');
  }

  const nativeValue = $derived.by(() => {
    if (kind === 'time') return value;
    const time = timestamp(value);
    if (!Number.isFinite(time)) return '';
    return kind === 'date' ? localDay(time) : localDateTime(time);
  });

  function changed(event: Event & { currentTarget: HTMLInputElement }) {
    if (!onTimeChange) return;
    const time = timestamp(event.currentTarget.value);
    if (Number.isFinite(time)) {
      onTimeChange(time);
    } else {
      event.currentTarget.setCustomValidity('Enter a valid date and time in ' + format + ' format.');
      event.currentTarget.reportValidity();
    }
  }

  function pick(event: Event & { currentTarget: HTMLInputElement }) {
    const chosen = event.currentTarget.value;
    input.setCustomValidity('');
    if (kind === 'time') {
      value = chosen;
      return;
    }
    if (!chosen) {
      value = '';
      return;
    }
    const time = +new Date(kind === 'date' ? chosen + 'T00:00' : chosen);
    value = kind === 'date' ? formatDate(time) : whenShort(time);
    onTimeChange?.(time);
  }

  function openPicker() {
    try {
      picker?.showPicker();
    } catch {
      input.focus();
    }
  }
</script>

<div class="waypoint-field">
  <label for={id}>{label}</label>
  <div class="date-time-field">
    <input
      {id}
      type="text"
      placeholder={format}
      title={'Use ' + format}
      {pattern}
      {required}
      {disabled}
      bind:this={input}
      bind:value
      oninput={() => input.setCustomValidity('')}
      onchange={changed}
    >
    {#if hasPicker}
      <button type="button" aria-label={'Open picker for ' + label.toLowerCase()} {disabled} onclick={openPicker}>
        <Icon name={kind === 'time' ? 'clock' : 'calendar'} size={15} />
      </button>
      <input class="native-picker" type={kind} step={kind === 'datetime-local' ? 1 : undefined} lang="en-GB" value={nativeValue} tabindex="-1" aria-hidden="true" bind:this={picker} onchange={pick}>
    {/if}
  </div>
</div>
