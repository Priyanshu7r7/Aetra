import '@angular/compiler';
import { of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { ProductTrashModalComponent } from './product-trash-modal.component';
import { LeadProduct } from '../../../../core/models/lead-product.interface';

const SAMPLE_DELETED: LeadProduct[] = [
  {
    id: 4,
    lead_id: 1,
    product_name: 'Live Jamnapari Meat & Breeding Goats',
    category: 'Animal Products',
    sub_category: 'Live Animals',
    destination_port: 'AEJEA',
    origin_country: 'IN',
    estimated_qty: 200,
    estimated_qty_unit: 'Units',
    incoterm: 'CIF',
    pipeline_stage: 1,
    updated_at: '2026-12-18T00:00:00Z',
  },
  {
    id: 2,
    lead_id: 1,
    product_name: 'Refined Sunflower Oil',
    category: 'Food & Agri',
    sub_category: 'Edible Oils',
    destination_port: 'USHOU',
    origin_country: 'IN',
    estimated_qty: 24,
    estimated_qty_unit: 'MT',
    incoterm: 'FOB',
    pipeline_stage: 3,
    hs_code: '151219',
    updated_at: '2026-12-11T00:00:00Z',
  },
];

function makeModal() {
  const api = {
    getDeletedLeadProducts: vi.fn().mockReturnValue(of([...SAMPLE_DELETED])),
    restoreLeadProduct: vi.fn().mockReturnValue(of({})),
    permanentDeleteLeadProduct: vi.fn().mockReturnValue(of({})),
    restoreAllLeadProducts: vi.fn().mockReturnValue(of({})),
    deleteAllLeadProducts: vi.fn().mockReturnValue(of({})),
  };
  const cdr = { detectChanges: vi.fn() };
  const confirm = { confirm: vi.fn().mockResolvedValue(true) };
  const zone = { run: (fn: () => any) => fn() };
  const comp = new ProductTrashModalComponent(api as any, cdr as any, confirm as any, zone as any);
  comp.leadId = 1;
  comp.ngOnInit();
  return { comp, api, confirm };
}

describe('ProductTrashModalComponent', () => {
  it('filters archived deals by search, navigates with arrows, and formats inspector fields', () => {
    const { comp } = makeModal();
    expect(comp.deletedProducts).toHaveLength(2);
    expect(comp.activeDeal?.id).toBe(4);
    expect(comp.formatQuantity(comp.activeDeal!)).toBe('200 Units');
    expect(comp.formatRouteText(comp.activeDeal!)).toBe('IN → AEJEA');
    expect(comp.getStageLabel(comp.activeDeal!.pipeline_stage)).toBe('Stage 1/7 · Buyer Qualification');

    comp.onKeydown({ key: 'ArrowDown', preventDefault: vi.fn() } as unknown as KeyboardEvent);
    expect(comp.activeDeal?.id).toBe(2);

    comp.searchQuery = '151219';
    comp.onSearchChange();
    expect(comp.filteredProducts.map((p) => p.id)).toEqual([2]);
  });

  it('supports single restore and multi-select batch restore', () => {
    const { comp, api } = makeModal();
    const restoredSpy = vi.fn();
    comp.restored.subscribe(restoredSpy);

    comp.toggleCheck(4);
    comp.toggleCheck(2);
    expect(comp.selectedIds.size).toBe(2);

    comp.restoreSelected();
    expect(api.restoreLeadProduct).toHaveBeenCalledTimes(2);
    expect(comp.deletedProducts).toHaveLength(0);
    expect(comp.selectedIds.size).toBe(0);
    expect(restoredSpy).toHaveBeenCalledTimes(1);
  });
});
