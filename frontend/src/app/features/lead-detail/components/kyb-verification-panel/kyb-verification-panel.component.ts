import { ChangeDetectorRef, Component, EventEmitter, Input, OnChanges, OnInit, Output, SimpleChanges } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { finalize } from 'rxjs/operators';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';
import { NormalizeInputDirective } from '../../../../shared/directives/normalize-input.directive';
import { cleanSingleLine, normalizeCodeUpper } from '../../../../core/utils/text-normalize.util';

@Component({
  selector: 'app-kyb-verification-panel',
  standalone: true,
  imports: [CommonModule, FormsModule, NormalizeInputDirective],
  templateUrl: './kyb-verification-panel.component.html',
  styleUrls: ['./kyb-verification-panel.component.css'],
})
export class KybVerificationPanelComponent implements OnInit, OnChanges {
  @Input() leadId!: number;
  @Input() initialTaxId = '';
  @Input() initialRegNumber = '';
  @Input() refreshTrigger = 0;

  @Output() uboUpdated = new EventEmitter<void>();
  @Output() identifiersSaved = new EventEmitter<void>();

  assessment: any = null;
  documents: any[] = [];
  historyLogs: any[] = [];

  taxIdInput = '';
  regNumberInput = '';
  isSavingNumbers = false;

  isLoading = false;
  uploadingBackup = false;
  showBackupFiles = false;
  showHistory = false;
  loadingHistory = false;

  constructor(private api: ApiService, private toast: ToastService, private cdr: ChangeDetectorRef) { }

  ngOnInit(): void {
    this.taxIdInput = this.initialTaxId || '';
    this.regNumberInput = this.initialRegNumber || '';
    if (this.leadId) this.loadKyb();
  }

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['initialTaxId'] && !this.isSavingNumbers && (this.taxIdInput === '' || this.initialTaxId)) {
      this.taxIdInput = this.initialTaxId || '';
    }
    if (changes['initialRegNumber'] && !this.isSavingNumbers && (this.regNumberInput === '' || this.initialRegNumber)) {
      this.regNumberInput = this.initialRegNumber || '';
    }
    if ((changes['leadId'] && !changes['leadId'].firstChange) || (changes['refreshTrigger'] && !changes['refreshTrigger'].firstChange)) {
      if (this.leadId) this.loadKyb();
      if (this.showHistory && this.leadId) this.loadHistory();
    }
  }

  loadKyb(): void {
    if (!this.leadId) return;
    this.isLoading = true;
    this.api.getLeadKYB(this.leadId).pipe(finalize(() => { this.isLoading = false; this.cdr.detectChanges(); })).subscribe({
      next: (res) => {
        this.assessment = res?.assessment || null;
        this.documents = res?.documents || [];
        if (this.assessment?.tax_validation) {
          this.taxIdInput = this.assessment.tax_validation.tax_id ?? this.taxIdInput;
          this.regNumberInput = this.assessment.tax_validation.registration_number ?? this.regNumberInput;
        }
        if (Array.isArray(res?.history)) {
          this.historyLogs = res.history;
        }
        if (this.documents.length > 0) {
          this.showBackupFiles = true;
        }
        this.cdr.detectChanges();
      },
      error: () => { },
    });
  }

  saveBuyerNumbers(): void {
    if (!this.leadId || this.isSavingNumbers) return;
    this.isSavingNumbers = true;
    this.taxIdInput = cleanSingleLine(normalizeCodeUpper(this.taxIdInput));
    this.regNumberInput = cleanSingleLine(normalizeCodeUpper(this.regNumberInput));
    this.api
      .updateLead(this.leadId, {
        tax_id: this.taxIdInput,
        registration_number: this.regNumberInput,
      })
      .pipe(finalize(() => { this.isSavingNumbers = false; this.cdr.detectChanges(); }))
      .subscribe({
        next: () => {
          this.toast.success('Buyer registration & tax numbers saved (synced to invoices & screening).');
          this.loadKyb();
          this.identifiersSaved.emit();
        },
        error: (err) => this.toast.error(err?.error?.error || 'Failed to save registration numbers.'),
      });
  }

  toggleHistory(): void {
    this.showHistory = !this.showHistory;
    if (this.showHistory && this.historyLogs.length === 0) {
      this.loadHistory();
    }
    this.cdr.detectChanges();
  }

  loadHistory(): void {
    if (!this.leadId) return;
    this.loadingHistory = true;
    this.api.getLeadComplianceHistory(this.leadId).pipe(finalize(() => { this.loadingHistory = false; this.cdr.detectChanges(); })).subscribe({
      next: (logs) => {
        this.historyLogs = Array.isArray(logs) ? logs : [];
        this.cdr.detectChanges();
      },
      error: () => {
        this.historyLogs = [];
        this.cdr.detectChanges();
      },
    });
  }

  onBackupFileSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input?.files?.[0];
    if (!file || !this.leadId) return;

    this.uploadingBackup = true;
    this.api
      .uploadKybDocument(this.leadId, 'trade_license', file)
      .pipe(
        finalize(() => {
          this.uploadingBackup = false;
          if (input) input.value = '';
          this.cdr.detectChanges();
        })
      )
      .subscribe({
        next: () => {
          this.toast.success('Backup file attached.');
          this.loadKyb();
          this.uboUpdated.emit();
        },
        error: (err) => this.toast.error(err?.error?.error || 'Failed to upload file.'),
      });
  }

  downloadDoc(doc: any): void {
    if (!doc?.id) return;
    this.api.downloadKybDocumentBlob(doc.id).subscribe({
      next: (blob) => {
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = doc.file_name || 'backup-file.pdf';
        a.click();
        window.URL.revokeObjectURL(url);
      },
      error: () => this.toast.error('Failed to download file.'),
    });
  }

  deleteDoc(doc: any): void {
    if (!doc?.id) return;
    this.api.deleteKybDocument(doc.id).subscribe({
      next: () => {
        this.toast.success('Attachment removed.');
        this.loadKyb();
        this.uboUpdated.emit();
      },
      error: (err) => this.toast.error(err?.error?.error || 'Failed to remove file.'),
    });
  }

  get visibleHistoryLogs(): any[] {
    return (this.historyLogs || []).filter((h) => {
      const trig = (h?.trigger_event || '').toUpperCase();
      if (trig !== 'MANUAL') return false;
      const etype = (h?.entity_type || '').toUpperCase();
      const res = (h?.result || '').toUpperCase();
      // Show 1 receipt row per manual scan (BUYER/COMPANY), surfacing PERSON only if it flagged a hit
      return etype !== 'PERSON' || res === 'POSSIBLE' || res === 'MATCH';
    });
  }

  formatTrigger(raw: string): string {
    switch ((raw || '').toUpperCase()) {
      case 'MANUAL':
        return 'Manual Check';
      case 'LEAD_CREATE':
        return 'Contact Added';
      case 'LEAD_UPDATE':
        return 'Details Updated';
      case 'CRON_RESCAN':
        return 'Scheduled Rescan';
      case 'CRON_ELEVATED':
        return 'Elevated Rescan';
      default:
        return raw || 'Check';
    }
  }

  formatTokenReceipt(log: any): string {
    if ((log?.tokens_used ?? 0) > 0) {
      return `-${log.tokens_used} Token`;
    }
    const tier = (log?.billing_tier || '').toUpperCase();
    const trig = (log?.trigger_event || '').toUpperCase();
    if (tier === 'SYSTEM_MONITOR' || trig === 'CRON_RESCAN' || trig === 'CRON_ELEVATED') {
      return 'System · 0 Tokens';
    }
    if (tier === 'FAILED_NO_CHARGE' || (log?.result || '').toUpperCase() === 'ERROR') {
      return 'Error · 0 Tokens';
    }
    return '0 Tokens';
  }

  tokenReceiptClass(log: any): string {
    if ((log?.tokens_used ?? 0) > 0) return 'warn';
    return 'neutral';
  }

  formatEngine(raw: string): string {
    switch ((raw || '').toUpperCase()) {
      case 'LIVE_OPENSANCTIONS':
        return 'Live Watchlists';
      case 'LIVE_GOV_WATCHLISTS':
        return 'Live Gov Watchlists';
      case 'LEGACY_SIMULATOR':
        return 'Legacy Simulator';
      case 'SIMULATOR':
        return 'Test Simulator';
      case 'API_ERROR':
        return 'API Error';
      default:
        return raw || 'Live Watchlists';
    }
  }

  get emailStatusClass(): string {
    const st = this.assessment?.email_check?.status;
    if (st === 'VERIFIED') return 'ok';
    if (st === 'FREE_WEBMAIL') return 'warn';
    if (st === 'INVALID_DOMAIN' || st === 'MISSING') return 'bad';
    return '';
  }

  get emailStatusLabel(): string {
    const st = this.assessment?.email_check?.status;
    const dom = this.assessment?.email_check?.domain;
    switch (st) {
      case 'VERIFIED':
        return `@${dom} — MX Verified`;
      case 'FREE_WEBMAIL':
        return `Free Webmail (@${dom})`;
      case 'INVALID_DOMAIN':
        return `Dead / Invalid Domain (@${dom})`;
      case 'MISSING':
        return 'Missing Email';
      default:
        return 'Unchecked';
    }
  }

  get taxFormatClass(): string {
    switch (this.assessment?.tax_validation?.format_status) {
      case 'VALID_FORMAT':
      case 'RECORDED':
        return 'ok';
      case 'INVALID_FORMAT':
        return 'bad';
      default:
        return 'muted';
    }
  }
}
