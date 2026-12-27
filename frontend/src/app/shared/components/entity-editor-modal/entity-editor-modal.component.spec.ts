import '@angular/compiler';
import { SimpleChange } from '@angular/core';
import { of, throwError } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { EntityEditorModalComponent } from './entity-editor-modal.component';
import { Lead } from '../../../core/models/lead.interface';

function makeModal(apiOverrides: Record<string, any> = {}) {
  const api = {
    updateLead: vi.fn().mockReturnValue(of({ id: 7 })),
    createLead: vi.fn().mockReturnValue(of({ id: 99 })),
    ...apiOverrides,
  };
  const toast = { success: vi.fn(), error: vi.fn(), warning: vi.fn() };
  const cdr = { detectChanges: vi.fn() };
  const zone = { run: (fn: () => any) => fn() };
  const comp = new EntityEditorModalComponent(api as any, toast as any, cdr as any, zone as any);
  return { comp, api, toast };
}

describe('EntityEditorModalComponent', () => {
  it('hydrates existing lead including full-name country -> ISO code, tax_id, mobile_no, and phone_no', () => {
    const { comp } = makeModal();
    const lead: Lead = {
      id: 42,
      organization_name: 'Alpha Grain Exporters LLC',
      contact_name: 'Robert Chen',
      email: 'r.chen@alphagrain.com',
      mobile_no: '+1 5550199234',
      phone_no: '+971 42345678',
      buyer_country: 'United Arab Emirates',
      tax_id: 'AE100234',
      buyer_address: '1200 Smith Street, Houston, TX',
      current_platform: 'Car Trade',
      lead_role: 'Importer',
      status: 'verified',
      score: 90,
      user_id: 1,
      products: [],
    };

    comp.isOpen = true;
    comp.lead = lead;
    comp.ngOnChanges({
      isOpen: new SimpleChange(false, true, true),
      lead: new SimpleChange(null, lead, true),
    });

    expect(comp.isEditMode).toBe(true);
    expect(comp.buyerCountry).toBe('AE');
    expect(comp.taxId).toBe('AE100234');
    expect(comp.mobileDialCode).toBe('+1');
    expect(comp.phoneDialCode).toBe('+971');
    expect(comp.leadRole).toBe('Importer');
  });

  it('normalizes fields and calls updateLead on edit save', () => {
    const { comp, api, toast } = makeModal();
    const savedEvents: any[] = [];
    comp.saved.subscribe((e) => savedEvents.push(e));

    comp.isOpen = true;
    comp.lead = {
      id: 15,
      organization_name: 'Acme',
      contact_name: 'Jane',
      email: '',
      mobile_no: '',
      buyer_country: 'AE',
      current_platform: 'Direct',
      lead_role: 'Importer',
      status: 'potential',
      score: 50,
      user_id: 1,
      products: [],
    };
    comp.ngOnChanges({ isOpen: new SimpleChange(false, true, true) });

    comp.organizationName = '  alpha trading llc ';
    comp.contactName = '  jane doe ';
    comp.email = 'OPS@ALPHA.COM ';
    comp.taxId = 'trn12345 ';
    comp.buyerAddress = 'dubai trade centre';
    comp.mobileNo = '';

    comp.save();

    expect(api.updateLead).toHaveBeenCalledWith(15, {
      organization_name: 'Alpha Trading LLC',
      contact_name: 'Jane Doe',
      email: 'ops@alpha.com',
      mobile_no: '',
      phone_no: '',
      buyer_country: 'AE',
      tax_id: 'TRN12345',
      buyer_address: 'Dubai trade centre',
      current_platform: 'Direct',
      lead_role: 'Importer',
    });
    expect(toast.success).toHaveBeenCalled();
    expect(savedEvents).toHaveLength(1);
    expect(savedEvents[0].mode).toBe('edit');
  });

  it('emits duplicateLead on 409 conflict when creating', () => {
    const { comp } = makeModal({
      createLead: vi.fn().mockReturnValue(
        throwError(() => ({
          status: 409,
          error: { error: 'Entity already registered', existing_lead_id: 12 },
        }))
      ),
    });
    const dupes: any[] = [];
    comp.duplicateLead.subscribe((d) => dupes.push(d));

    comp.isOpen = true;
    comp.lead = null;
    comp.ngOnChanges({ isOpen: new SimpleChange(false, true, true) });
    comp.organizationName = 'Alpha Corp LLC';
    comp.contactName = 'Robert Chen';

    comp.save();

    expect(dupes).toEqual([{ message: 'Entity already registered', existingLeadId: 12 }]);
  });
});
