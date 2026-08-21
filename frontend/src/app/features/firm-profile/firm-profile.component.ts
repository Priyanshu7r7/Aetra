import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { ApiService } from '../../core/services/api.service';
import { ShortcutService } from '../../core/services/shortcut.service';
import { finalize } from 'rxjs/operators';
import { COUNTRIES, CURRENCIES } from '../../core/constants/countries.constants';

import { PremiumCountrySelectComponent } from '../../shared/components/premium-country-select/premium-country-select.component';
import { HelpTooltipComponent } from '../../shared/components/help-tooltip/help-tooltip.component';
import { getTaxFieldsForCountry, TaxField } from '../../core/constants/tax-metadata.constants';

@Component({
  selector: 'app-firm-profile',
  standalone: true,
  imports: [CommonModule, FormsModule, PremiumCountrySelectComponent, HelpTooltipComponent],
  templateUrl: './firm-profile.component.html',
  styleUrl: './firm-profile.component.css'
})
export class FirmProfileComponent implements OnInit {
  isSavingFirm = false;
  countries = COUNTRIES;
  currencies = CURRENCIES;
  showSuccess = false;
  previewUrl: string | null = null;
  dynamicFields: TaxField[] = [];

  firmProfile: any = {
    company_name: '', company_address: '', 
    firm_country: 'IN', default_currency: 'USD',
    iec_code: '', gstin: '', ad_code: '',
    vat_number: '', eori_number: '', ein_number: '', abn_number: '', trn_number: '',
    tax_id_1: '', tax_id_2: '', tax_id_3: '',
    generic_tax_id: '', generic_trade_license: '',
    bank_name: '', bank_branch: '', bank_account_no: '', bank_swift: '', bank_iban: '',
    default_loading_port: '', default_payment_term: '', default_incoterm: '',
    rodtep_rate: '', company_logo_path: '', company_stamp_path: '', signature_path: '',
    stuck_days_limit: 14, idle_days_limit: 5, export_declaration_days_limit: 30, margin_drop_alert_threshold: 2.0
  };

  baseUrl = '';

  constructor(
    private api: ApiService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private shortcutService: ShortcutService
  ) {
    this.baseUrl = this.api.getBaseUrl();
  }

  ngOnInit() {
    this.updateDynamicFields();
    this.fetchFirmProfile();

    this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'SAVE') {
        this.saveFirmProfile();
      }
    });
  }

  fetchFirmProfile() {
    this.api.getFirmProfile().subscribe({
      next: (data: any) => {
        this.zone.run(() => {
          if (data && data.id) {
            this.firmProfile = data;
            // Native migration for older records
            if (this.firmProfile.firm_country === 'IN' && !this.firmProfile.tax_id_1 && this.firmProfile.iec_code) {
               this.firmProfile.tax_id_1 = this.firmProfile.iec_code;
               this.firmProfile.tax_id_2 = this.firmProfile.gstin;
               this.firmProfile.tax_id_3 = this.firmProfile.ad_code;
            }
            this.updateDynamicFields();
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {} // No profile yet
    });
  }

  saveFirmProfile() {
    if (!this.firmProfile.company_name) return;
    
    // Sync legacy India compliance fields
    if (this.firmProfile.firm_country === 'IN') {
      this.firmProfile.iec_code = this.firmProfile.tax_id_1;
      this.firmProfile.gstin = this.firmProfile.tax_id_2;
      this.firmProfile.ad_code = this.firmProfile.tax_id_3;
    }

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
          this.isSavingFirm = false;
          this.firmProfile = data;
          this.showSuccess = true;
          this.cdr.detectChanges();
          setTimeout(() => {
            this.showSuccess = false;
            this.cdr.detectChanges();
          }, 3000);
        });
      },
      error: (err: any) => {
        this.zone.run(() => {
          this.isSavingFirm = false;
          this.cdr.detectChanges();
        });
        console.error('Failed to save firm profile:', err);
        alert('Failed to save firm profile.');
      }
    });
  }

  uploadFirmFile(event: Event, fileType: 'stamp' | 'signature' | 'logo') {
    const input = event.target as HTMLInputElement;
    if (!input.files || !input.files[0]) return;

    const formData = new FormData();
    formData.append('file', input.files[0]);

    let upload$;
    if (fileType === 'stamp') upload$ = this.api.uploadFirmStamp(formData);
    else if (fileType === 'signature') upload$ = this.api.uploadFirmSignature(formData);
    else upload$ = this.api.uploadFirmLogo(formData);

    upload$.subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          if (fileType === 'stamp') this.firmProfile.company_stamp_path = res.path;
          else if (fileType === 'signature') this.firmProfile.signature_path = res.path;
          else this.firmProfile.company_logo_path = res.path;
          this.cdr.detectChanges();
        });
      },
      error: (err: any) => {
        console.error(`🔴 Critical: Failed to upload ${fileType}:`, err);
        alert(`Failed to upload ${fileType}. Please check server logs.`);
      }
    });
  }

  openPreview(path: string) {
    if (!path) return;
    this.previewUrl = `${this.baseUrl}/${path}`;
    this.cdr.detectChanges();
  }

  closePreview() {
    this.previewUrl = null;
    this.cdr.detectChanges();
  }

  updateDynamicFields() {
    this.dynamicFields = getTaxFieldsForCountry(this.firmProfile.firm_country);
    this.cdr.detectChanges();
  }

  isMac(): boolean {
    if (typeof navigator === 'undefined') return false;
    return navigator.platform.toUpperCase().indexOf('MAC') >= 0;
  }
}
