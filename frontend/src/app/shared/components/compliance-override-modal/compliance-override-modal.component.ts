import { Component, Input, Output, EventEmitter, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { SanctionsScreeningLog } from '../../../core/models/sanctions-screening-log.interface';
import { ApiService } from '../../../core/services/api.service';

@Component({
  selector: 'app-compliance-override-modal',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './compliance-override-modal.component.html',
  styleUrls: ['./compliance-override-modal.component.scss']
})
export class ComplianceOverrideModalComponent implements OnInit {
  @Input() screeningLog!: SanctionsScreeningLog;
  @Output() overrideSubmitted = new EventEmitter<void>();
  @Output() cancelled = new EventEmitter<void>();

  decision: string = '';
  reason: string = '';
  referenceDocument: string = '';
  isSubmitting: boolean = false;
  errorMessage: string = '';

  constructor(private api: ApiService) {}

  ngOnInit(): void {}

  get entityTypeLabel(): string {
    if (!this.screeningLog?.entity_type) return 'entity';
    return this.screeningLog.entity_type.toLowerCase().replace('_', ' ');
  }

  get similarityScore(): number {
    return this.screeningLog?.score ? Math.round(this.screeningLog.score * 100) : 0;
  }

  get isMatch(): boolean {
    return this.screeningLog?.result === 'MATCH';
  }

  get minChars(): number {
    return this.isMatch ? 50 : 20;
  }

  get currentChars(): number {
    return this.reason ? this.reason.trim().length : 0;
  }

  get reasonPlaceholder(): string {
    if (this.isMatch) {
      return 'Provide detailed justification. Minimum 50 characters. You must also provide a reference document below.';
    }
    return "Explain why this is a false positive. Minimum 20 characters. Example: 'Buyer is Gulf Almaz Trading LLC, incorporated in UAE reg. 123456, a different company from the Russian entity.'";
  }

  get isFormValid(): boolean {
    if (!this.decision) return false;
    if (this.currentChars < this.minChars) return false;
    if (this.isMatch && (!this.referenceDocument || this.referenceDocument.trim().length === 0)) return false;
    return true;
  }

  submitOverride(): void {
    if (!this.isFormValid) return;
    
    this.isSubmitting = true;
    this.errorMessage = '';

    const payload = {
      screening_log_id: this.screeningLog.id,
      decision: this.decision,
      reason: this.reason.trim(),
      reference_document: this.referenceDocument.trim()
    };

    this.api.createComplianceOverride(payload).subscribe({
      next: () => {
        this.isSubmitting = false;
        this.overrideSubmitted.emit();
      },
      error: (err: any) => {
        this.isSubmitting = false;
        this.errorMessage = err.error?.error || 'An error occurred while submitting the override.';
      }
    });
  }

  cancel(): void {
    this.cancelled.emit();
  }
}
