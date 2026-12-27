import {
  ChangeDetectorRef,
  Component,
  ElementRef,
  EventEmitter,
  HostListener,
  Input,
  NgZone,
  OnChanges,
  Optional,
  Output,
  SimpleChanges,
  ViewChild,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { AsYouType, CountryCode, isPossiblePhoneNumber, parsePhoneNumberFromString } from 'libphonenumber-js';
import { finalize, timeout } from 'rxjs/operators';
import { ApiService } from '../../../core/services/api.service';
import { ToastService } from '../../../core/services/toast.service';
import { AccessControlService, AssignableOwner } from '../../../core/services/access-control.service';
import { AuthService } from '../../../core/services/auth.service';
import { Lead } from '../../../core/models/lead.interface';
import { DIAL_CODES, TRADE_COUNTRIES } from '../../../core/constants/trade-countries';
import {
  buildCountryLookup,
  CountryMeta,
  resolveCountryDisplay,
} from '../../../features/contacts/utils/contacts-triage.util';
import { NormalizeInputDirective } from '../../directives/normalize-input.directive';
import {
  normalizeCodeUpper,
  normalizeEmail,
  normalizeEntityTitle,
  normalizeSentence,
  normalizeSmartTitle,
} from '../../../core/utils/text-normalize.util';

@Component({
  selector: 'app-entity-editor-modal',
  standalone: true,
  imports: [CommonModule, FormsModule, NormalizeInputDirective],
  templateUrl: './entity-editor-modal.component.html',
  styleUrls: ['./entity-editor-modal.component.css'],
})
export class EntityEditorModalComponent implements OnChanges {
  @Input() isOpen = false;
  @Input() lead: Lead | null = null;
  @Input() focusField?: 'tax_id' | 'buyer_address';
  @Input() defaultUserId = 1;

  @Output() closed = new EventEmitter<void>();
  @Output() saved = new EventEmitter<{ mode: 'create' | 'edit'; lead?: Lead }>();
  @Output() duplicateLead = new EventEmitter<{ message: string; existingLeadId: number }>();

  @ViewChild('taxIdInput') taxIdInput?: ElementRef<HTMLInputElement>;
  @ViewChild('addressInput') addressInput?: ElementRef<HTMLInputElement>;

  readonly tradeCountries = TRADE_COUNTRIES;
  readonly dialCodes = DIAL_CODES;
  readonly countryLookup: ReadonlyMap<string, CountryMeta> = buildCountryLookup(TRADE_COUNTRIES);

  readonly roleOptions = ['Importer', 'Exporter', 'Broker', 'Buyer Mandate', 'Seller Mandate'];

  organizationName = '';
  contactName = '';
  email = '';
  mobileNo = '';
  phoneNo = '';
  mobileDialCode = '+91';
  phoneDialCode = '+91';
  selectedMobileCountry = 'IN';
  selectedPhoneCountry = 'IN';
  buyerCountry = '';
  taxId = '';
  buyerAddress = '';
  currentPlatform = '';
  leadRole = 'Importer';
  assignedOwnerUserId: number | null = null;
  assignableOwners: AssignableOwner[] = [];
  private loadedForUserId: number | null = null;

  isSaving = false;
  formErrorMessage: string | null = null;
  formErrorField: string | null = null;

  constructor(
    private api: ApiService,
    private toast: ToastService,
    private cdr: ChangeDetectorRef,
    private zone: NgZone,
    @Optional() private accessControl?: AccessControlService,
    @Optional() private authService?: AuthService
  ) {}

  get canAssignOwner(): boolean {
    if (this.isEditMode) return false;
    const role = (this.authService?.getUserRole() || '').toLowerCase();
    return role === 'firm_owner' || role === 'manager' || role === 'super_admin';
  }

  get isEditMode(): boolean {
    return !!this.lead?.id;
  }

  get availableRoleOptions(): string[] {
    const cur = (this.leadRole || '').trim();
    if (cur && !this.roleOptions.includes(cur)) {
      return [...this.roleOptions, cur];
    }
    return this.roleOptions;
  }

  ngOnChanges(changes: SimpleChanges): void {
    if ((changes['isOpen'] || changes['lead'] || changes['focusField']) && this.isOpen) {
      this.hydrateFromInput();
      if (this.canAssignOwner) {
        this.loadAssignableOwners();
      }
    }
  }

  private get effectiveCreatorId(): number | null {
    const authId = Number(this.authService?.getCurrentUser()?.id || 0);
    if (authId > 0) return authId;
    const fallback = Number(this.defaultUserId || 0);
    return fallback > 0 ? fallback : null;
  }

  private loadAssignableOwners(): void {
    if (!this.accessControl) return;
    const actorId = this.effectiveCreatorId;
    if (this.loadedForUserId !== null && this.loadedForUserId !== actorId) {
      this.assignableOwners = [];
    }
    this.loadedForUserId = actorId;
    this.accessControl.getAssignableUsers().subscribe({
      next: (users) => {
        this.zone.run(() => {
          if (!this.isOpen || this.isEditMode) return;
          this.assignableOwners = users || [];
          if (
            this.assignableOwners.length > 0 &&
            (!this.assignedOwnerUserId ||
              !this.assignableOwners.some((u) => Number(u.id) === Number(this.assignedOwnerUserId)))
          ) {
            const self = actorId
              ? this.assignableOwners.find((u) => Number(u.id) === actorId)
              : undefined;
            this.assignedOwnerUserId = self ? Number(self.id) : Number(this.assignableOwners[0].id);
          }
          this.cdr.detectChanges();
        });
      },
      error: () => {
        if (this.loadedForUserId === actorId) {
          this.loadedForUserId = null;
        }
      }
    });
  }

  formatOwnerRole(role: string): string {
    const r = (role || '').toLowerCase();
    if (r === 'firm_owner') return 'Owner';
    if (r === 'manager') return 'Manager';
    if (r === 'individual') return 'Individual';
    if (r === 'super_admin') return 'Admin';
    return 'Employee';
  }

  @HostListener('window:keydown.escape', ['$event'])
  onEscapeKey(ev: Event): void {
    if (!this.isOpen || this.isSaving) return;
    ev.stopPropagation();
    this.close();
  }

  hydrateFromInput(): void {
    this.formErrorMessage = null;
    this.formErrorField = null;
    this.isSaving = false;

    if (!this.lead) {
      this.organizationName = '';
      this.contactName = '';
      this.email = '';
      this.mobileNo = '';
      this.phoneNo = '';
      this.mobileDialCode = '+91';
      this.phoneDialCode = '+91';
      this.selectedMobileCountry = 'IN';
      this.selectedPhoneCountry = 'IN';
      this.buyerCountry = '';
      this.taxId = '';
      this.buyerAddress = '';
      this.currentPlatform = '';
      this.leadRole = 'Exporter';
      this.assignedOwnerUserId = this.effectiveCreatorId;
      return;
    }

    const resolvedCountry = resolveCountryDisplay(this.lead.buyer_country, this.countryLookup);
    const normalizedCountryCode = resolvedCountry?.code || this.lead.buyer_country || '';

    this.organizationName = this.lead.organization_name || '';
    this.contactName = this.lead.contact_name || '';
    this.email = this.lead.email || '';
    this.buyerCountry = normalizedCountryCode;
    this.taxId = this.lead.tax_id || '';
    this.buyerAddress = this.lead.buyer_address || '';
    this.currentPlatform = this.lead.current_platform || '';
    this.leadRole = this.lead.lead_role || 'Importer';

    this.mobileDialCode = '+91';
    this.selectedMobileCountry = 'IN';
    this.mobileNo = '';

    if (this.lead.mobile_no && this.lead.mobile_no.includes(' ')) {
      const parts = this.lead.mobile_no.trim().split(/\s+/);
      if (parts[0].startsWith('+')) {
        this.mobileDialCode = parts[0];
        this.mobileNo = parts.slice(1).join(' ');
      } else {
        this.mobileNo = this.lead.mobile_no;
      }
    } else if (this.lead.mobile_no) {
      this.mobileNo = this.lead.mobile_no;
    }

    this.phoneDialCode = this.mobileDialCode;
    this.selectedPhoneCountry = this.selectedMobileCountry;
    this.phoneNo = '';

    if (this.lead.phone_no && this.lead.phone_no.includes(' ')) {
      const parts = this.lead.phone_no.trim().split(/\s+/);
      if (parts[0].startsWith('+')) {
        this.phoneDialCode = parts[0];
        this.phoneNo = parts.slice(1).join(' ');
      } else {
        this.phoneNo = this.lead.phone_no;
      }
    } else if (this.lead.phone_no) {
      this.phoneNo = this.lead.phone_no;
    }

    if (normalizedCountryCode && this.dialCodes.some((d) => d.code === normalizedCountryCode)) {
      const countryDial = this.dialCodes.find((d) => d.code === normalizedCountryCode);
      this.selectedMobileCountry = normalizedCountryCode;
      this.selectedPhoneCountry = normalizedCountryCode;
      if (countryDial && !this.lead.mobile_no) {
        this.mobileDialCode = countryDial.dialCode;
      }
      if (countryDial && !this.lead.phone_no) {
        this.phoneDialCode = countryDial.dialCode;
      }
    } else {
      const mobileDial = this.dialCodes.find((d) => d.dialCode === this.mobileDialCode);
      if (mobileDial) this.selectedMobileCountry = mobileDial.code;
      const phoneDial = this.dialCodes.find((d) => d.dialCode === this.phoneDialCode);
      if (phoneDial) this.selectedPhoneCountry = phoneDial.code;
    }

    if (this.focusField === 'tax_id') {
      setTimeout(() => this.taxIdInput?.nativeElement?.focus(), 60);
    } else if (this.focusField === 'buyer_address') {
      setTimeout(() => this.addressInput?.nativeElement?.focus(), 60);
    }
  }

  onBuyerCountryChange(): void {
    const country = this.tradeCountries.find((c) => c.code === this.buyerCountry);
    if (country) {
      if (country.dialCode) {
        this.mobileDialCode = country.dialCode;
        this.phoneDialCode = country.dialCode;
      }
      this.selectedMobileCountry = country.code;
      this.selectedPhoneCountry = country.code;
      this.onMobileNumberType();
      this.onPhoneNumberType();
    }
  }

  onMobileCountryCodeChange(): void {
    const dial = this.dialCodes.find((d) => d.code === this.selectedMobileCountry);
    if (dial) {
      this.mobileDialCode = dial.dialCode;
      this.buyerCountry = dial.code;
      this.selectedPhoneCountry = dial.code;
      this.phoneDialCode = dial.dialCode;
    }
    this.onMobileNumberType();
    this.onPhoneNumberType();
  }

  onPhoneCountryCodeChange(): void {
    const dial = this.dialCodes.find((d) => d.code === this.selectedPhoneCountry);
    if (dial) {
      this.phoneDialCode = dial.dialCode;
      if (!this.buyerCountry) {
        this.buyerCountry = dial.code;
      }
    }
    this.onPhoneNumberType();
  }

  onMobileNumberType(): void {
    if (!this.mobileNo) return;
    if (this.mobileNo.trim().startsWith('+')) {
      const parsed = parsePhoneNumberFromString(this.mobileNo.trim());
      if (parsed && parsed.country) {
        const dial = this.dialCodes.find((d) => d.code === parsed.country);
        if (dial) {
          this.selectedMobileCountry = dial.code;
          this.selectedPhoneCountry = dial.code;
          this.mobileDialCode = dial.dialCode;
          this.phoneDialCode = dial.dialCode;
          this.buyerCountry = dial.code;
          this.mobileNo = parsed.nationalNumber;
          return;
        }
      }
    }
    const dial =
      this.dialCodes.find((d) => d.code === this.selectedMobileCountry) ||
      this.dialCodes.find((d) => d.dialCode === this.mobileDialCode);
    if (dial) {
      this.mobileNo = new AsYouType(dial.code as CountryCode).input(this.mobileNo);
    }
  }

  onPhoneNumberType(): void {
    if (!this.phoneNo) return;
    if (this.phoneNo.trim().startsWith('+')) {
      const parsed = parsePhoneNumberFromString(this.phoneNo.trim());
      if (parsed && parsed.country) {
        const dial = this.dialCodes.find((d) => d.code === parsed.country);
        if (dial) {
          this.selectedPhoneCountry = dial.code;
          this.phoneDialCode = dial.dialCode;
          this.phoneNo = parsed.nationalNumber;
          return;
        }
      }
    }
    const dial =
      this.dialCodes.find((d) => d.code === this.selectedPhoneCountry) ||
      this.dialCodes.find((d) => d.dialCode === this.phoneDialCode);
    if (dial) {
      this.phoneNo = new AsYouType(dial.code as CountryCode).input(this.phoneNo);
    }
  }

  close(): void {
    if (this.isSaving) return;
    this.closed.emit();
  }

  save(): void {
    if (this.isSaving) return;
    this.formErrorMessage = null;
    this.formErrorField = null;

    if (!this.organizationName.trim() || !this.contactName.trim()) {
      this.formErrorMessage = 'Company / Organization Name and Key Contact Name are required.';
      this.formErrorField = !this.organizationName.trim() ? 'organization_name' : 'contact_name';
      return;
    }

    if (this.mobileNo.trim()) {
      const fullMobile = `${this.mobileDialCode} ${this.mobileNo.trim()}`;
      if (!isPossiblePhoneNumber(fullMobile)) {
        const dial = this.dialCodes.find((d) => d.dialCode === this.mobileDialCode);
        const codeName = dial ? (dial.code === 'GB' ? 'UK' : dial.code) : this.mobileDialCode;
        this.formErrorMessage = `Invalid mobile number format for ${codeName}.`;
        this.formErrorField = 'mobile_no';
        return;
      }
    }

    if (this.phoneNo.trim()) {
      const fullPhone = `${this.phoneDialCode} ${this.phoneNo.trim()}`;
      if (!isPossiblePhoneNumber(fullPhone)) {
        const dial = this.dialCodes.find((d) => d.dialCode === this.phoneDialCode);
        const codeName = dial ? (dial.code === 'GB' ? 'UK' : dial.code) : this.phoneDialCode;
        this.formErrorMessage = `Invalid phone number format for ${codeName}.`;
        this.formErrorField = 'phone_no';
        return;
      }
    }

    const cleanMobile = this.mobileNo.trim() ? `${this.mobileDialCode} ${this.mobileNo.trim()}` : '';
    const cleanPhone = this.phoneNo.trim() ? `${this.phoneDialCode} ${this.phoneNo.trim()}` : '';

    const basePayload = {
      organization_name: normalizeEntityTitle(this.organizationName),
      contact_name: normalizeSmartTitle(this.contactName),
      email: normalizeEmail(this.email),
      mobile_no: cleanMobile,
      phone_no: cleanPhone,
      buyer_country: this.buyerCountry,
      tax_id: normalizeCodeUpper(this.taxId),
      buyer_address: normalizeSentence(this.buyerAddress),
      current_platform: this.currentPlatform?.trim()
        ? normalizeSmartTitle(this.currentPlatform)
        : 'Direct',
      lead_role: this.leadRole,
    };

    this.isSaving = true;

    if (this.isEditMode && this.lead) {
      this.api
        .updateLead(this.lead.id, basePayload)
        .pipe(
          timeout(15000),
          finalize(() => {
            this.zone.run(() => {
              this.isSaving = false;
              this.cdr.detectChanges();
            });
          })
        )
        .subscribe({
          next: (updatedLead: any) => {
            this.zone.run(() => {
              this.toast.success('Entity profile updated.');
              this.saved.emit({ mode: 'edit', lead: updatedLead || { ...this.lead!, ...basePayload } });
              this.cdr.detectChanges();
            });
          },
          error: (err) => {
            this.zone.run(() => {
              const apiError =
                err?.error?.error || err?.message || 'Failed to update entity profile. Please try again.';
              this.formErrorMessage = apiError;
              this.formErrorField = apiError.toLowerCase().includes('mobile') ? 'mobile_no' : null;
              this.cdr.detectChanges();
            });
          },
        });
    } else {
      const createPayload: Partial<Lead> = {
        ...basePayload,
        product: '',
        products: [] as any,
      };
      const creatorId = this.effectiveCreatorId;
      if (creatorId) {
        createPayload.user_id = creatorId;
      }
      if (this.canAssignOwner && this.assignedOwnerUserId && this.assignedOwnerUserId > 0) {
        createPayload.owner_user_id = Number(this.assignedOwnerUserId);
      }
      this.api
        .createLead(createPayload)
        .pipe(
          timeout(15000),
          finalize(() => {
            this.zone.run(() => {
              this.isSaving = false;
              this.cdr.detectChanges();
            });
          })
        )
        .subscribe({
          next: (createdLead: any) => {
            this.zone.run(() => {
              this.toast.success('Contact created.');
              this.saved.emit({ mode: 'create', lead: createdLead });
              this.cdr.detectChanges();
            });
          },
          error: (err) => {
            this.zone.run(() => {
              if (err?.status === 409 && err?.error?.existing_lead_id) {
                this.duplicateLead.emit({
                  message: err.error.error,
                  existingLeadId: err.error.existing_lead_id,
                });
                return;
              }
              const apiError =
                err?.error?.error || err?.message || 'Failed to create contact. Please try again.';
              this.formErrorMessage = apiError;
              this.formErrorField = apiError.toLowerCase().includes('mobile') ? 'mobile_no' : null;
              this.cdr.detectChanges();
            });
          },
        });
    }
  }
}
