import { Component, OnInit, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { GovernanceService } from '../../core/services/governance.service';
import { ToastService } from '../../core/services/toast.service';
import { ShortcutService } from '../../core/services/shortcut.service';
import { finalize } from 'rxjs/operators';
import { COUNTRIES, CURRENCIES } from '../../core/constants/countries.constants';

import { PremiumCountrySelectComponent } from '../../shared/components/premium-country-select/premium-country-select.component';
import { CountrySelectComponent } from '../../shared/components/country-select/country-select.component';
import { CustomSelectComponent } from '../../shared/components/custom-select/custom-select';
import { HelpTooltipComponent } from '../../shared/components/help-tooltip/help-tooltip.component';
import { NormalizeInputDirective } from '../../shared/directives/normalize-input.directive';
import {
  cleanSingleLine,
  normalizeCodeUpper,
  normalizeCompactCode,
  normalizeEmail,
  normalizeEntityTitle,
  normalizeSentence,
  normalizeSmartTitle
} from '../../core/utils/text-normalize.util';
import { getTaxFieldsForCountry, TaxField } from '../../core/constants/tax-metadata.constants';
import {
  getSectorLicenseLabel,
  getSectorLicensesForCountry,
  SectorLicenseCatalogEntry
} from '../../core/utils/category-schema.util';

@Component({
  selector: 'app-firm-profile',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, PremiumCountrySelectComponent, CountrySelectComponent, CustomSelectComponent, HelpTooltipComponent, NormalizeInputDirective],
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
  phoneCountryCode: string = '+1';
  phoneNumber: string = '';

  firmProfile: any = {
    company_name: '', company_address: '', 
    email: '', phone: '',
    firm_country: 'IN', default_currency: 'USD',
    iec_code: '', gstin: '', ad_code: '',
    vat_number: '', eori_number: '', ein_number: '', abn_number: '', trn_number: '',
    tax_id_1: '', tax_id_2: '', tax_id_3: '',
    generic_tax_id: '', generic_trade_license: '',
    sector_licenses: {} as Record<string, string>,
    bank_name: '', bank_branch: '', bank_account_no: '', bank_swift: '', bank_iban: '',
    default_loading_port: '', default_payment_term: '', default_incoterm: '',
    rodtep_rate: '', company_logo_path: '', company_stamp_path: '', signature_path: '',
    stuck_days_limit: 14, idle_days_limit: 5, export_declaration_days_limit: 30, margin_drop_alert_threshold: 2.0
  };

  baseUrl = '';
  showAddSectorLicense = false;
  selectedNewLicenseKey = '';
  newLicenseValue = '';
  private backendSectorLicenseLabels: Record<string, string> = {};
  private sectorLicenseReqSeq = 0;

  constructor(
    private api: ApiService,
    private govService: GovernanceService,
    private toast: ToastService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    private shortcutService: ShortcutService
  ) {
    this.baseUrl = this.api.getBaseUrl();
  }

  availableSectorLicenseSelectOptions: { label: string; value: string }[] = [];

  ngOnInit() {
    this.updateDynamicFields();
    this.refreshSectorLicenseSelectOptions();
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
            if (!this.firmProfile.sector_licenses || typeof this.firmProfile.sector_licenses !== 'object') {
              this.firmProfile.sector_licenses = {};
            }
            // Native migration for older records
            if (this.firmProfile.firm_country === 'IN' && !this.firmProfile.tax_id_1 && this.firmProfile.iec_code) {
               this.firmProfile.tax_id_1 = this.firmProfile.iec_code;
               this.firmProfile.tax_id_2 = this.firmProfile.gstin;
               this.firmProfile.tax_id_3 = this.firmProfile.ad_code;
            }
            if (this.firmProfile.phone) {
               // Find the longest matching country code
               const matchingCountry = this.countries
                 .filter((c: any) => this.firmProfile.phone.startsWith(c.phoneCode))
                 .sort((a: any, b: any) => b.phoneCode.length - a.phoneCode.length)[0];

               if (matchingCountry) {
                 this.phoneCountryCode = matchingCountry.phoneCode;
                 this.phoneNumber = this.firmProfile.phone.substring(matchingCountry.phoneCode.length).trim();
               } else {
                 this.phoneCountryCode = '+1';
                 this.phoneNumber = this.firmProfile.phone;
               }
            } else if (this.firmProfile.firm_country) {
               const defaultCountry = this.countries.find(c => c.code === this.firmProfile.firm_country);
               if (defaultCountry && defaultCountry.phoneCode) {
                 this.phoneCountryCode = defaultCountry.phoneCode;
               }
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
    
    this.firmProfile.company_name = normalizeEntityTitle(this.firmProfile.company_name);
    this.firmProfile.company_address = normalizeSentence(this.firmProfile.company_address);
    this.firmProfile.email = normalizeEmail(this.firmProfile.email);
    this.firmProfile.bank_name = normalizeEntityTitle(this.firmProfile.bank_name);
    this.firmProfile.bank_branch = normalizeSmartTitle(this.firmProfile.bank_branch);
    this.firmProfile.bank_account_no = normalizeCompactCode(this.firmProfile.bank_account_no);
    this.firmProfile.bank_swift = normalizeCompactCode(this.firmProfile.bank_swift);
    this.firmProfile.bank_iban = normalizeCompactCode(this.firmProfile.bank_iban);
    for (const f of this.dynamicFields) {
      if (this.firmProfile[f.key]) {
        this.firmProfile[f.key] = normalizeCompactCode(this.firmProfile[f.key]);
      }
    }

    // Sync legacy India compliance fields
    if (this.firmProfile.firm_country === 'IN') {
      this.firmProfile.iec_code = this.firmProfile.tax_id_1;
      this.firmProfile.gstin = this.firmProfile.tax_id_2;
      this.firmProfile.ad_code = this.firmProfile.tax_id_3;
    }

    if (this.phoneNumber) {
      this.firmProfile.phone = cleanSingleLine(`${this.phoneCountryCode} ${this.phoneNumber}`);
    } else {
      this.firmProfile.phone = '';
    }

    if (this.firmProfile?.sector_licenses && typeof this.firmProfile.sector_licenses === 'object') {
      const cleaned: Record<string, string> = {};
      for (const [k, v] of Object.entries(this.firmProfile.sector_licenses)) {
        const norm = cleanSingleLine(normalizeCodeUpper(String(v || '')));
        if (norm) cleaned[k] = norm;
      }
      this.firmProfile.sector_licenses = cleaned;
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
          if (data?.pending_approval && data?.profile) {
            this.firmProfile = data.profile;
            this.govService.refreshPendingCount();
            this.toast.warning(data.message || 'Bank detail change held pending Four-Eyes approval.');
          } else {
            this.firmProfile = data;
          }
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

  bankActionBusy = false;

  revertBankDetails() {
    if (this.bankActionBusy) return;
    this.bankActionBusy = true;
    this.govService.revertBankChange().subscribe({
      next: () => {
        this.zone.run(() => {
          this.bankActionBusy = false;
          this.toast.success('Bank details reverted to previous verified account.');
          this.fetchFirmProfile();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.bankActionBusy = false;
          this.toast.error(err?.error?.error || 'Could not revert bank details.');
        });
      }
    });
  }

  acknowledgeBankDetails() {
    if (this.bankActionBusy) return;
    this.bankActionBusy = true;
    this.govService.acknowledgeBankChange().subscribe({
      next: () => {
        this.zone.run(() => {
          this.bankActionBusy = false;
          this.toast.success('Bank change acknowledged. Outbound document emailing resumed.');
          this.fetchFirmProfile();
        });
      },
      error: (err) => {
        this.zone.run(() => {
          this.bankActionBusy = false;
          this.toast.error(err?.error?.error || 'Could not acknowledge bank change.');
        });
      }
    });
  }

  onCountryChange(countryCode: string) {
    this.updateDynamicFields();
    if (countryCode) {
      const match = this.countries.find(c => c.code.toUpperCase() === countryCode.toUpperCase());
      if (match && match.phoneCode) {
        this.phoneCountryCode = match.phoneCode;
      }
    }
    this.cdr.detectChanges();
  }

  updateDynamicFields() {
    this.dynamicFields = getTaxFieldsForCountry(this.firmProfile.firm_country);
    this.refreshSectorLicenseSelectOptions();
    this.cdr.detectChanges();
  }

  refreshSectorLicenseSelectOptions(): void {
    const existing = new Set(this.savedSectorLicenseKeys);
    const applyOptions = (entries: { key: string; label: string }[]) => {
      const nextLabels: Record<string, string> = {};
      for (const e of entries) {
        nextLabels[e.key] = e.label;
      }
      this.backendSectorLicenseLabels = nextLabels;
      this.availableSectorLicenseSelectOptions = entries
        .filter((e) => !existing.has(e.key))
        .map((e) => ({ label: e.label, value: e.key }));
      if (
        this.showAddSectorLicense &&
        !this.availableSectorLicenseSelectOptions.some((o) => o.value === this.selectedNewLicenseKey)
      ) {
        this.selectedNewLicenseKey = this.availableSectorLicenseSelectOptions[0]?.value || '';
      }
    };

    applyOptions(getSectorLicensesForCountry(this.firmProfile?.firm_country));

    const country = (this.firmProfile?.firm_country || '').trim();
    const reqId = ++this.sectorLicenseReqSeq;
    this.api.getProductSectorLicenses(country).subscribe({
      next: (res: any) => {
        if (reqId !== this.sectorLicenseReqSeq) return;
        const list = Array.isArray(res?.licenses) ? res.licenses : [];
        if (list.length > 0) {
          this.zone.run(() => {
            applyOptions(list);
            this.cdr.detectChanges();
          });
        }
      },
      error: () => {}
    });
  }

  get savedSectorLicenseKeys(): string[] {
    const map = this.firmProfile?.sector_licenses;
    if (!map || typeof map !== 'object') return [];
    return Object.keys(map).filter((k) => map[k] !== null && map[k] !== undefined);
  }

  get availableSectorLicenseOptions(): SectorLicenseCatalogEntry[] {
    const existing = new Set(this.savedSectorLicenseKeys);
    return getSectorLicensesForCountry(this.firmProfile?.firm_country).filter((e) => !existing.has(e.key));
  }

  getSectorLicenseLabel(key: string): string {
    return this.backendSectorLicenseLabels[key] || getSectorLicenseLabel(key);
  }

  openAddSectorLicense(): void {
    this.refreshSectorLicenseSelectOptions();
    const opts = this.availableSectorLicenseOptions;
    this.selectedNewLicenseKey = opts[0]?.key || '';
    this.newLicenseValue = '';
    this.showAddSectorLicense = true;
  }

  confirmAddSectorLicense(): void {
    const k = (this.selectedNewLicenseKey || '').trim();
    const v = cleanSingleLine(normalizeCodeUpper(this.newLicenseValue));
    if (!k || !v) return;
    if (!this.firmProfile.sector_licenses || typeof this.firmProfile.sector_licenses !== 'object') {
      this.firmProfile.sector_licenses = {};
    }
    this.firmProfile.sector_licenses = { ...this.firmProfile.sector_licenses, [k]: v };
    this.refreshSectorLicenseSelectOptions();
    this.showAddSectorLicense = false;
    this.newLicenseValue = '';
    this.cdr.detectChanges();
  }

  removeSectorLicense(key: string): void {
    if (!this.firmProfile.sector_licenses) return;
    const copy = { ...this.firmProfile.sector_licenses };
    delete copy[key];
    this.firmProfile.sector_licenses = copy;
    this.refreshSectorLicenseSelectOptions();
    this.cdr.detectChanges();
  }

  isMac(): boolean {
    if (typeof navigator === 'undefined') return false;
    return navigator.platform.toUpperCase().indexOf('MAC') >= 0;
  }
}
