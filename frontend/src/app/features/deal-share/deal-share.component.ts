import { Component, OnInit, ChangeDetectorRef, HostBinding } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { AuthService } from '../../core/services/auth.service';
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';
import { A4DocumentPreviewComponent } from '../../shared/components/a4-document-preview/a4-document-preview.component';

@Component({
  selector: 'app-deal-share',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, A4DocumentPreviewComponent],
  templateUrl: './deal-share.component.html',
  styleUrls: ['./deal-share.component.css']
})
export class DealShareComponent implements OnInit {
  token: string | null = null;
  deal: any = null;
  loading = true;
  acknowledging = false;
  error: string | null = null;
  pipelineStages = PIPELINE_STAGES;
  isDarkMode = true;

  // Document Preview
  viewingDoc: any = null;
  parsedDocData: any = {};
  isDownloadingPdf = false;
  @HostBinding('class.light-mode') get isLightMode() { return !this.isDarkMode; }

  get currentUser(): any {
    return this.authService.getCurrentUser();
  }

  get isLoggedIn(): boolean {
    return this.authService.isLoggedIn();
  }

  constructor(
    private route: ActivatedRoute,
    private router: Router,
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    public authService: AuthService
  ) {}

  logout() {
    this.authService.logout('/share-auth?returnUrl=' + encodeURIComponent(this.router.url));
  }

  ngOnInit() {
    const savedTheme = localStorage.getItem('deal-share-theme');
    if (savedTheme === 'light') this.isDarkMode = false;

    this.token = this.route.snapshot.paramMap.get('token');
    if (this.token) {
      this.fetchSharedDeal();
    } else {
      this.error = 'This deal status link is no longer valid.';
      this.loading = false;
    }
  }

  toggleTheme() {
    this.isDarkMode = !this.isDarkMode;
    localStorage.setItem('deal-share-theme', this.isDarkMode ? 'dark' : 'light');
  }

  fetchSharedDeal() {
    if (!this.token) return;
    this.api.getSharedDeal(this.token).subscribe({
      next: (res) => {
        this.deal = res;
        this.loading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        if (err.status === 401) {
          this.router.navigate(['/share-auth'], { queryParams: { returnUrl: this.router.url } });
          return;
        }
        this.error = err.error?.error || 'This deal status link is no longer valid.';
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }

  acknowledgeDeal() {
    if (!this.token) return;
    this.acknowledging = true;
    this.api.acknowledgeSharedDeal(this.token).subscribe({
      next: () => {
        this.deal.buyer_acknowledged_at = new Date().toISOString();
        this.acknowledging = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        if (err.status === 401) {
          this.router.navigate(['/share-auth'], { queryParams: { returnUrl: this.router.url } });
          return;
        }
        alert(err.error?.error || 'Failed to acknowledge deal.');
        this.acknowledging = false;
        this.cdr.detectChanges();
      }
    });
  }

  goBack() {
    this.router.navigate(['/share-auth'], { queryParams: { returnUrl: this.router.url } });
  }

  getPhaseForDocType(docType: string): number {
    switch (docType) {
      case 'Quotation':
      case 'ProformaInvoice':
      case 'SalesContract':
        return 1;
      case 'LcComplianceReport':
        return 2;
      case 'PackingList':
      case 'ShippingInstructions':
        return 3;
      case 'ShippingBillDataSheet':
        return 4;
      case 'CommercialInvoice':
      case 'CertificateOfOrigin':
      case 'NonDgDeclaration':
      case 'DangerousGoodsDeclaration':
        return 6;
      case 'BankCoverLetter':
      case 'BillOfExchange':
      case 'RodtepClaimSheet':
        return 7;
      default:
        return 1;
    }
  }

  get groupedDocuments(): { phase: number, docs: any[] }[] {
    if (!this.deal?.finalized_documents) return [];
    
    const groups = new Map<number, any[]>();
    for (const doc of this.deal.finalized_documents) {
      const p = this.getPhaseForDocType(doc.doc_type);
      if (!groups.has(p)) groups.set(p, []);
      groups.get(p)!.push(doc);
    }
    
    return Array.from(groups.entries())
      .map(([phase, docs]) => ({ phase, docs }))
      .sort((a, b) => a.phase - b.phase);
  }

  getPhaseName(phaseId: number): string {
    const stage = this.pipelineStages.find(s => s.id === phaseId);
    return stage ? (stage.sub || stage.label) : `Phase ${phaseId}`;
  }

  openDocument(doc: any) {
    if (doc.doc_data) {
      this.viewingDoc = doc;
      try {
        this.parsedDocData = JSON.parse(doc.doc_data);
      } catch (e) {
        this.parsedDocData = {};
      }
    } else if (doc.file_path) {
      window.open(this.api.getDocumentUrl(doc.file_path), '_blank');
    } else if (doc.id) {
      this.downloadPDF(doc.id, doc.doc_number || doc.doc_type);
    }
  }

  closeDocumentPreview() {
    this.viewingDoc = null;
  }

  downloadCurrentDoc() {
    if (!this.viewingDoc) return;
    this.downloadPDF(this.viewingDoc.id, this.viewingDoc.doc_number || this.viewingDoc.doc_type);
  }

  private downloadPDF(docId: number, filenamePrefix: string) {
    this.isDownloadingPdf = true;
    this.api.downloadPDF(docId).subscribe({
      next: (blob: any) => {
        this.isDownloadingPdf = false;
        if (blob.type === 'application/json') {
          blob.text().then((text: string) => {
            const data = JSON.parse(text);
            if (data.status === 'processing') {
              alert('Document is generating on the server. Please wait a moment and try downloading again.');
            }
          });
          return;
        }
        const url = window.URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `${filenamePrefix}.pdf`;
        a.click();
        window.URL.revokeObjectURL(url);
      },
      error: (err) => {
        this.isDownloadingPdf = false;
        console.error('Failed to download PDF', err);
        alert('Failed to load document. It may not be ready yet.');
      }
    });
  }

  isPhaseCompleted(stageId: number): boolean {
    if (!this.deal) return false;
    if (this.deal.is_closed) return true;
    return this.deal.current_phase_number > stageId;
  }

  getCompletedAt(stageId: number): string | null {
    if (!this.deal?.completed_phases) return null;
    const phase = this.deal.completed_phases.find((p: any) => p.stage_id === stageId);
    return phase ? phase.completed_at : null;
  }

  get progressPercent(): number {
    if (!this.deal) return 0;
    const total = this.pipelineStages.length;
    const current = this.deal.current_phase_number || 1;
    return Math.round(((current - 1) / (total - 1)) * 100);
  }
}
