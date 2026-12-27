import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ComplianceMatrix } from '../../../../core/models/compliance-rule.interface';

@Component({
  selector: 'app-compliance-accordion',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './compliance-accordion.component.html',
  styleUrls: ['./compliance-accordion.component.css']
})
export class ComplianceAccordionComponent {
  @Input() isExpanded = false;
  @Input() product: any;
  @Input() complianceRule: any;
  @Input() complianceMatrix: ComplianceMatrix | null = null;
  @Input() originFullName: string = '';
  @Input() destinationFullName: string = '';
  @Input() isFetchingCompliance: boolean = false;
  @Input() complianceMessage: string = '';

  @Output() toggleExpand = new EventEmitter<void>();

  get mergedRequiredDocuments(): { key: string; label: string; statute?: string; isPermit: boolean }[] {
    const out: { key: string; label: string; statute?: string; isPermit: boolean }[] = [];
    const seen = new Set<string>();

    for (const item of this.complianceMatrix?.checklist || []) {
      if (!item?.is_mandatory || !item?.slot_key) continue;
      const clean = item.slot_key.toLowerCase();
      if (seen.has(clean)) continue;
      seen.add(clean);
      const label = item.name || this.formatVaultSlotName(item.slot_key);
      out.push({ key: item.slot_key, label, statute: item.statute, isPermit: this.isGovernmentPermit(clean, label) });
    }

    for (const slot of this.complianceRule?.required_vault_slots || []) {
      const clean = String(slot || '').toLowerCase();
      if (!clean || seen.has(clean)) continue;
      seen.add(clean);
      const label = this.formatVaultSlotName(slot);
      out.push({ key: slot, label, isPermit: this.isGovernmentPermit(clean, label) });
    }
    return out;
  }

  private isGovernmentPermit(key: string, label: string): boolean {
    const txt = `${key} ${label}`.toLowerCase();
    return /(permit|certificate of origin|\bcoo\b|phytosanitary|veterinary|health cert|halal|icegate|shipping bill|export declaration|ebrc|edpms|saber|saso|moccae|fumigation|inspection|lab|coa|nafeza|cbam|eudr|customs|license|licence)/.test(txt);
  }

  get permitDocuments(): { key: string; label: string; statute?: string; isPermit: boolean }[] {
    return this.mergedRequiredDocuments.filter(d => d.isPermit);
  }

  get standardDocuments(): { key: string; label: string; statute?: string; isPermit: boolean }[] {
    return this.mergedRequiredDocuments.filter(d => !d.isPermit);
  }

  hasComplianceDoc(slotName: string): boolean {
    if (!this.product || !this.product.documents) return false;
    const clean = slotName.toLowerCase();
    return this.product.documents.some((d: any) => String(d.doc_slot || '').toLowerCase() === clean);
  }

  formatVaultSlotName(slot: string): string {
    const clean = String(slot || '').trim().toLowerCase();
    if (clean === 'coo') {
      return 'Certificate of Origin (CoO)';
    }
    return slot.replace(/_/g, ' ').replace(/\b\w/g, l => l.toUpperCase());
  }
}
