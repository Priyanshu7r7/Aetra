import { Component, OnInit, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';

@Component({
  selector: 'app-data-pack',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './data-pack.component.html',
  styleUrls: ['./data-pack.component.css']
})
export class DataPackComponent implements OnInit {
  token: string | null = null;
  pack: any = null;
  loading = true;
  error: string | null = null;
  downloadingExcel = false;

  constructor(
    private route: ActivatedRoute,
    private api: ApiService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit() {
    this.token = this.route.snapshot.paramMap.get('token');
    if (this.token) {
      this.fetchDataPack();
    } else {
      this.error = "This Data Pack link is invalid.";
      this.loading = false;
    }
  }

  fetchDataPack() {
    if (!this.token) return;
    this.api.getDataPack(this.token).subscribe({
      next: (res) => {
        this.pack = res;
        this.loading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.error = err.error?.error || "This Data Pack link is no longer valid.";
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }

  downloadExcel() {
    if (!this.token || this.downloadingExcel) return;
    this.downloadingExcel = true;
    
    // Instead of using HttpClient for blob, we can just trigger a standard window download
    // because the backend endpoint returns the Excel file directly.
    const url = `${this.api.getBaseUrl()}/api/public/datapack/${this.token}/excel`;
    window.location.href = url;
    
    setTimeout(() => {
      this.downloadingExcel = false;
      this.cdr.detectChanges();
    }, 1500);
  }

  copyJson() {
    if (!this.pack) return;
    navigator.clipboard.writeText(JSON.stringify(this.pack, null, 2)).then(() => {
      alert("JSON copied to clipboard!");
    });
  }

  downloadPdf(doc: any) {
    if (!doc.file_path) return;
    const url = `${this.api.getBaseUrl()}/api/uploads/${doc.file_path}`;
    window.open(url, '_blank');
  }

  openWhatsAppSummary() {
    if (!this.pack) return;
    const text = `*SHIPMENT DATA PACK*\n\nShipper: ${this.pack.company_name}\nConsignee: ${this.pack.buyer_name}\n\n*ROUTING*\nPOL: ${this.pack.loading_port}\nPOD: ${this.pack.destination_port}\n\n*CARGO*\nCommodity: ${this.pack.product_name}\nHS Code: ${this.pack.hs_code}\nQuantity: ${this.pack.quantity} ${this.pack.quantity_unit}\nGross Weight: ${this.pack.gross_weight} ${this.pack.weight_unit}\n\n*CONTAINER*\nContainer: ${this.pack.container_number || 'TBA'}\nSeal: ${this.pack.seal_no || 'TBA'}\n\nPowered by Revoxim`;
    const url = `https://wa.me/?text=${encodeURIComponent(text)}`;
    window.open(url, '_blank');
  }
}
