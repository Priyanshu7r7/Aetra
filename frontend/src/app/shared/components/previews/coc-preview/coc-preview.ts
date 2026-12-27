import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-coc-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './coc-preview.html',
  styleUrl: './coc-preview.css',
})
export class CocPreview extends BaseDocumentPreviewComponent {
  get standardsList(): string[] {
    const list = this.parsedData?.standards_list;
    if (Array.isArray(list) && list.length > 0) {
      return list;
    }
    return [
      'ISO 9001:2015 (Quality Management System)',
      'ISO/IEC 17050-1:2004 (Supplier\'s Declaration of Conformity)',
    ];
  }

  get hasThirdPartyRef(): boolean {
    const val = this.getValue('third_party_cert_no', '');
    return !!(this.parsedData?.has_third_party_ref || (val && val !== '—'));
  }

  get verificationHash(): string {
    return this.parsedData?.verification_hash || 'SHA256-PENDING-CANONICAL-EXECUTION';
  }

  get verificationQrUrl(): string {
    return this.parsedData?.verification_qr_url || 'https://app.revoxim.com/verify/coc';
  }
}
