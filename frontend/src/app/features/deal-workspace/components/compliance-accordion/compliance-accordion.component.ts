import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';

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
  @Input() originFullName: string = '';
  @Input() destinationFullName: string = '';
  @Input() isFetchingCompliance: boolean = false;
  @Input() complianceMessage: string = '';

  @Output() toggleExpand = new EventEmitter<void>();

  hasComplianceDoc(slotName: string): boolean {
    if (!this.product || !this.product.documents) return false;
    return this.product.documents.some((d: any) => d.doc_slot === slotName);
  }

  formatVaultSlotName(slot: string): string {
    return slot.replace(/_/g, ' ').replace(/\b\w/g, l => l.toUpperCase());
  }
}
