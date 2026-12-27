import '@angular/compiler';
import { FormControl } from '@angular/forms';
import { describe, expect, it, vi } from 'vitest';
import { NormalizeInputDirective } from './normalize-input.directive';

describe('NormalizeInputDirective blur synchronization', () => {
  it('updates DOM value and NgControl strictly when normalized output changes', () => {
    const nativeElement = { value: 'alpha grain exporters llc' } as HTMLInputElement;
    const control = new FormControl(nativeElement.value);
    const emissions: string[] = [];
    control.valueChanges.subscribe((v) => emissions.push(String(v)));
    const setValueSpy = vi.spyOn(control, 'setValue');

    const dir = new NormalizeInputDirective(
      { nativeElement } as any,
      { control } as any
    );
    dir.mode = 'entity';

    dir.onBlur();
    expect(nativeElement.value).toBe('Alpha Grain Exporters LLC');
    expect(control.value).toBe('Alpha Grain Exporters LLC');
    expect(setValueSpy).toHaveBeenCalledTimes(1);
    expect(setValueSpy).toHaveBeenCalledWith('Alpha Grain Exporters LLC', { emitEvent: true });
    expect(emissions).toEqual(['Alpha Grain Exporters LLC']);

    // Second blur on already-normalized value must be a strict no-op (zero extra emissions)
    dir.onBlur();
    expect(setValueSpy).toHaveBeenCalledTimes(1);
    expect(emissions).toEqual(['Alpha Grain Exporters LLC']);
  });

  it('acts as a no-op when mode is none', () => {
    const nativeElement = { value: '  kept untouched  ' } as HTMLInputElement;
    const control = new FormControl(nativeElement.value);
    const setValueSpy = vi.spyOn(control, 'setValue');

    const dir = new NormalizeInputDirective(
      { nativeElement } as any,
      { control } as any
    );
    dir.mode = 'none';
    dir.onBlur();

    expect(nativeElement.value).toBe('  kept untouched  ');
    expect(setValueSpy).not.toHaveBeenCalled();
  });
});
