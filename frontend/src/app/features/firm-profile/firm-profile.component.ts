import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../core/services/api.service';
import { finalize } from 'rxjs/operators';

@Component({
  selector: 'app-firm-profile',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './firm-profile.component.html',
  styleUrl: './firm-profile.component.css'
})
export class FirmProfileComponent implements OnInit {
  isSavingFirm = false;
  firmProfile: any = {
    company_name: '', company_address: '', iec_code: '', gstin: '', ad_code: '',
    bank_name: '', bank_branch: '', bank_account_no: '', bank_swift: '', bank_iban: '',
    default_loading_port: '', default_payment_term: '', default_incoterm: '',
    rodtep_rate: '', company_stamp_path: '', signature_path: ''
  };

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  ngOnInit() {
    this.fetchFirmProfile();
  }

  fetchFirmProfile() {
    this.api.getFirmProfile().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          if (data && data.id) {
            this.firmProfile = data;
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {} // No profile yet
    });
  }

  saveFirmProfile() {
    if (!this.firmProfile.company_name) return;
    this.isSavingFirm = true;

    this.api.saveFirmProfile(this.firmProfile).pipe(
      finalize(() => {
        this.zone.run(() => {
          this.isSavingFirm = false;
          this.cdr.detectChanges();
        });
      })
    ).subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          this.firmProfile = data;
          // Show a floating toast or just alert
          this.cdr.detectChanges();
        });
      },
      error: (err: any) => {
        console.error('Failed to save firm profile:', err);
        alert('Failed to save firm profile.');
      }
    });
  }

  uploadFirmFile(event: Event, fileType: 'stamp' | 'signature') {
    const input = event.target as HTMLInputElement;
    if (!input.files || !input.files[0]) return;

    const formData = new FormData();
    formData.append('file', input.files[0]);

    const upload$ = fileType === 'stamp'
      ? this.api.uploadFirmStamp(formData)
      : this.api.uploadFirmSignature(formData);

    upload$.subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          if (fileType === 'stamp') {
            this.firmProfile.company_stamp_path = res.path;
          } else {
            this.firmProfile.signature_path = res.path;
          }
          this.cdr.detectChanges();
        });
      },
      error: (err: any) => {
        console.error(`Failed to upload ${fileType}:`, err);
        alert(`Failed to upload ${fileType}.`);
      }
    });
  }
}
