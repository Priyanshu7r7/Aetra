import { Component, Input, Output, EventEmitter, OnChanges, SimpleChanges, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import {
  TraceabilityMode,
  TraceabilityProfile,
  TraceabilityParseResult,
  getTraceabilityProfile,
  isCountableQuantityUnit,
  parseAndMergeTraceabilityRanges
} from '../../../../core/utils/traceability.util';

@Component({
  selector: 'app-shipment-traceability',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './shipment-traceability.component.html',
  styleUrls: ['./shipment-traceability.component.css']
})
export class ShipmentTraceabilityComponent implements OnChanges {
  @Input() hsCode = '';
  @Input() productId: number | null = null;
  @Input() shipmentId: number | null = null;
  @Input() shipmentQty = 0;
  @Input() qtyUnit = '';
  @Input() isCreatingNew = false;
  @Input() mode: TraceabilityMode = 'NONE';
  @Input() refValue = '';
  @Input() meta: any = null;

  @Output() modeChange = new EventEmitter<TraceabilityMode>();
  @Output() refValueChange = new EventEmitter<string>();
  @Output() metaChange = new EventEmitter<any>();
  @Output() manifestUploaded = new EventEmitter<void>();

  profile: TraceabilityProfile = getTraceabilityProfile('');
  previewParse: TraceabilityParseResult = {
    valid: true,
    count: 0,
    normalizedRef: '',
    overlapMerged: false,
    parityStatus: 'UNSPECIFIED'
  };
  isUploading = false;
  private expandedOverride: boolean | null = null;

  constructor(
    private api: ApiService,
    private toast: ToastService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['hsCode']) {
      this.profile = getTraceabilityProfile(this.hsCode);
    }
    if (changes['shipmentId']) {
      this.expandedOverride = null;
    }
    this.recomputePreview();
  }

  get hasSavedData(): boolean {
    return (
      this.mode !== 'NONE' ||
      Boolean((this.refValue || '').trim()) ||
      Boolean(this.normalizedMeta?.annex_attached)
    );
  }

  get isExpanded(): boolean {
    if (this.hasSavedData) return true;
    if (this.expandedOverride !== null) return this.expandedOverride;
    return this.profile.trackingTier === 'SERIAL';
  }

  expandWithDefault(): void {
    this.expandedOverride = true;
    const defaultMode: TraceabilityMode = this.profile.trackingTier === 'LOT' ? 'SINGLE' : 'RANGE';
    if (this.mode === 'NONE') {
      this.selectMode(defaultMode);
    } else {
      this.cdr.markForCheck();
    }
  }

  expandForManifest(): void {
    this.expandedOverride = true;
    this.selectMode('MANIFEST');
  }

  get normalizedMeta(): any {
    if (!this.meta) return {};
    if (typeof this.meta === 'string') {
      try {
        return JSON.parse(this.meta) || {};
      } catch {
        return {};
      }
    }
    return this.meta;
  }

  get activeCount(): number {
    if (this.mode === 'RANGE') {
      return this.previewParse.valid ? this.previewParse.count : 0;
    }
    if (this.mode === 'SINGLE') {
      return (this.refValue || '').trim() ? 1 : 0;
    }
    if (this.mode === 'MANIFEST') {
      return Number(this.normalizedMeta?.count) || 0;
    }
    return 0;
  }

  get isCountableUnit(): boolean {
    return isCountableQuantityUnit(this.qtyUnit);
  }

  get parityStatus(): 'MATCHED' | 'MISMATCH' | 'UNSPECIFIED' {
    if (this.profile.trackingTier !== 'SERIAL' || !this.isCountableUnit) return 'UNSPECIFIED';
    if (this.mode === 'RANGE') return this.previewParse.parityStatus;
    const qty = Number(this.shipmentQty) || 0;
    const cnt = this.activeCount;
    if (qty > 0 && cnt > 0) {
      return cnt === Math.round(qty) ? 'MATCHED' : 'MISMATCH';
    }
    return 'UNSPECIFIED';
  }

  selectMode(nextMode: TraceabilityMode): void {
    if (nextMode === 'NONE') {
      const hadRef = Boolean((this.refValue || '').trim());
      if (this.mode !== 'NONE') {
        this.mode = 'NONE';
        this.modeChange.emit('NONE');
      }
      if (hadRef) {
        this.refValue = '';
        this.refValueChange.emit('');
      }
      if (!this.normalizedMeta?.annex_attached) {
        this.expandedOverride = false;
      }
      this.recomputePreview();
      this.cdr.markForCheck();
      return;
    }
    if (this.mode === nextMode) return;
    this.mode = nextMode;
    this.modeChange.emit(nextMode);
    this.recomputePreview();
    this.cdr.markForCheck();
  }

  onRefInput(val: string): void {
    this.refValue = val;
    if (this.mode === 'NONE' && val.trim()) {
      const nextMode: TraceabilityMode = this.profile.trackingTier === 'LOT' ? 'SINGLE' : 'RANGE';
      this.mode = nextMode;
      this.modeChange.emit(nextMode);
    }
    this.refValueChange.emit(val);
    this.recomputePreview();
    this.cdr.markForCheck();
  }

  applyNormalizedMerge(): void {
    if (this.mode === 'RANGE' && this.previewParse.valid && this.previewParse.normalizedRef) {
      this.refValue = this.previewParse.normalizedRef;
      this.refValueChange.emit(this.refValue);
      this.recomputePreview();
      this.cdr.markForCheck();
    }
  }

  onScheduleSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input?.files?.[0];
    if (!file) return;

    if (!this.productId || !this.shipmentId || this.isCreatingNew) {
      this.toast.warning('Save this shipment first before attaching an identification schedule file.');
      input.value = '';
      return;
    }

    const formData = new FormData();
    formData.append('document', file);
    formData.append('stage', '3');
    formData.append('doc_slot', 'id_manifest');
    formData.append('shipment_id', String(this.shipmentId));
    formData.append('notes', `Identification / serial schedule attached to shipment (${file.name})`);

    this.isUploading = true;
    this.cdr.markForCheck();

    this.api.uploadProductDocument(this.productId, formData).subscribe({
      next: (doc: any) => {
        this.isUploading = false;
        const summary = doc?.extracted_data?.traceability_summary;
        const nextMeta: any = {
          ...(this.normalizedMeta || {}),
          annex_attached: true,
          manifest_doc_id: doc?.id,
          manifest_doc_name: doc?.file_name || file.name,
          manifest_slot: 'id_manifest',
          ...(summary || {})
        };
        this.meta = nextMeta;
        this.metaChange.emit(nextMeta);

        if (this.mode === 'NONE' || !this.refValue.trim()) {
          this.mode = 'MANIFEST';
          this.modeChange.emit('MANIFEST');
          if (summary?.normalized_ref) {
            this.refValue = summary.normalized_ref;
            this.refValueChange.emit(summary.normalized_ref);
          }
        }

        if (summary?.duplicate_count > 0) {
          this.toast.warning(`Schedule uploaded, but detected ${summary.duplicate_count} duplicate ID(s) in CSV.`);
        } else if (summary?.count > 0) {
          this.toast.success(`Verified ${summary.count} unique IDs from ${file.name}`);
        } else {
          this.toast.success(`Schedule ${file.name} attached to this shipment`);
        }

        this.recomputePreview();
        this.manifestUploaded.emit();
        input.value = '';
        this.cdr.markForCheck();
      },
      error: (err: any) => {
        this.isUploading = false;
        this.toast.error(err?.error?.error || 'Failed to attach identification schedule');
        input.value = '';
        this.cdr.markForCheck();
      }
    });
  }

  private recomputePreview(): void {
    if (this.mode === 'RANGE') {
      this.previewParse = parseAndMergeTraceabilityRanges(
        this.refValue,
        Number(this.shipmentQty) || 0,
        this.profile.trackingTier,
        this.qtyUnit
      );
    } else {
      this.previewParse = {
        valid: true,
        count: this.activeCount,
        normalizedRef: this.refValue,
        overlapMerged: false,
        parityStatus: 'UNSPECIFIED'
      };
    }
  }
}
