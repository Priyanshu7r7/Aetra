import '@angular/compiler';
import { SimpleChange } from '@angular/core';
import { describe, expect, it, vi } from 'vitest';
import { FilterComboboxComponent } from './filter-combobox.component';
import type { FilterFacetOption } from '../../utils/contacts-triage.util';

const MONTH_OPTIONS: FilterFacetOption[] = [
  { value: '10', label: 'October', count: 5 },
  { value: '11', label: 'November', count: 1 },
  { value: '12', label: 'December', count: 9 },
];

function makeComponent(): {
  comp: FilterComboboxComponent;
  cdr: { markForCheck: ReturnType<typeof vi.fn> };
} {
  const host = { nativeElement: { contains: () => true } } as any;
  const cdr = { markForCheck: vi.fn() };
  const comp = new FilterComboboxComponent(host, cdr as any);
  comp.label = 'Month';
  comp.allLabel = 'All';
  comp.kind = 'calendar';
  comp.options = MONTH_OPTIONS;
  comp.ngOnChanges({
    options: new SimpleChange([], MONTH_OPTIONS, true),
  });
  return { comp, cdr };
}

describe('FilterComboboxComponent', () => {
  it('builds stable menuItems with trackBy keys and preserves references across hover', () => {
    const { comp } = makeComponent();
    comp.openMenu();

    expect(comp.menuItems.map((i) => i.key)).toEqual(['__ALL__', 'opt:10', 'opt:11', 'opt:12']);
    expect(comp.totalCount).toBe(15);

    const beforeHover = comp.menuItems;
    comp.onOptionHover(2);
    expect(comp.highlightedIdx).toBe(2);
    expect(comp.menuItems).toBe(beforeHover);
    expect(comp.trackByMenuItem(2, comp.menuItems[2])).toBe('opt:11');
  });

  it('prevents mousedown blur before click and emits selected month value', () => {
    const { comp } = makeComponent();
    const emitted: string[] = [];
    comp.valueChange.subscribe((v) => emitted.push(v));

    comp.openMenu();
    const preventDefault = vi.fn();
    comp.onOptionMouseDown({ preventDefault } as unknown as MouseEvent);
    expect(preventDefault).toHaveBeenCalledTimes(1);

    comp.selectValue('12');
    expect(comp.value).toBe('12');
    expect(comp.selectedOption?.label).toBe('December');
    expect(comp.isOpen).toBe(false);
    expect(emitted).toEqual(['12']);
  });

  it('supports search filtering, keyboard navigation, and inline clear', () => {
    const { comp } = makeComponent();
    const emitted: string[] = [];
    comp.valueChange.subscribe((v) => emitted.push(v));

    comp.openMenu();
    comp.query = 'dec';
    comp.onSearchInput();
    expect(comp.menuItems.map((i) => i.value)).toEqual(['12']);

    comp.onKeydown({ key: 'Enter', preventDefault: vi.fn() } as unknown as KeyboardEvent);
    expect(comp.value).toBe('12');
    expect(comp.isOpen).toBe(false);

    const stopPropagation = vi.fn();
    comp.clearSelection({ stopPropagation } as unknown as Event);
    expect(stopPropagation).toHaveBeenCalledTimes(1);
    expect(comp.value).toBe('');
    expect(emitted).toEqual(['12', '']);
  });
});
