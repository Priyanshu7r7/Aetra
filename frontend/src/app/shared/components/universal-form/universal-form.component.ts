import { Component, Input, OnInit, OnChanges, OnDestroy, SimpleChanges, Output, EventEmitter } from '@angular/core';
import { FormGroup, FormControl, Validators, ReactiveFormsModule } from '@angular/forms';
import { CommonModule } from '@angular/common';
import { Subscription } from 'rxjs';
import { computeDefaultSyncSelection, getScopeBadgeInfo, isFieldOwnedByFirmCountry } from '../../../core/utils/category-schema.util';
import { NormalizeInputMode } from '../../../core/utils/text-normalize.util';
import { NormalizeInputDirective } from '../../directives/normalize-input.directive';

@Component({
  selector: 'app-universal-form',
  standalone: true,
  imports: [CommonModule, ReactiveFormsModule, NormalizeInputDirective],
  templateUrl: './universal-form.component.html',
  styleUrls: ['./universal-form.component.css']
})
export class UniversalFormComponent implements OnInit, OnChanges, OnDestroy {
  @Input() schema: any = null; // The JSON schema from the Go backend
  @Input() initialData: any = null;
  @Input() firmDefaults: Record<string, string> | null = null;
  @Input() firmCountry = '';
  @Input() autoFilledKeys: string[] = [];
  @Input() userSyncToggles: Record<string, boolean> = {};
  @Output() formChange = new EventEmitter<any>();
  @Output() syncKeysChange = new EventEmitter<string[]>();
  @Output() syncTogglesChange = new EventEmitter<Record<string, boolean>>();

  form: FormGroup = new FormGroup({});
  fields: { key: string, config: any }[] = [];
  private sub?: Subscription;
  private lastSchemaJson = '';

  ngOnInit() {
    if (!this.lastSchemaJson && this.schema) {
      this.buildForm();
    }
  }

  ngOnChanges(changes: SimpleChanges) {
    // 1. Only rebuild the form if the schema structure actually changed
    if (changes['schema']) {
      const newJson = JSON.stringify(this.schema || {});
      if (newJson !== this.lastSchemaJson) {
        this.buildForm();
        return;
      }
    }

    // 2. If initialData changed externally, patch values non-destructively without rebuilding FormGroup
    if (changes['initialData'] && this.form && Object.keys(this.form.controls).length > 0) {
      const parsed = this.parseInitialData();
      if (!this.isDataEqual(parsed, this.form.value)) {
        this.form.patchValue(parsed, { emitEvent: false });
      }
      this.emitSyncKeys();
    } else if ((changes['firmDefaults'] || changes['firmCountry']) && this.form && Object.keys(this.form.controls).length > 0) {
      this.emitSyncKeys();
    }
  }

  ngOnDestroy() {
    this.sub?.unsubscribe();
  }

  private isDataEqual(a: any, b: any): boolean {
    if (!a && !b) return true;
    if (!a || !b) return false;
    const aKeys = Object.keys(a);
    const bKeys = Object.keys(b);
    if (aKeys.length !== bKeys.length) return false;
    for (const key of aKeys) {
      const valA = a[key] === null || a[key] === undefined ? '' : String(a[key]);
      const valB = b[key] === null || b[key] === undefined ? '' : String(b[key]);
      if (valA !== valB) return false;
    }
    return true;
  }

  private parseInitialData(): any {
    if (!this.initialData) return {};
    if (typeof this.initialData === 'string') {
      try {
        return JSON.parse(this.initialData);
      } catch (e) {
        return {};
      }
    }
    return this.initialData;
  }

  private buildForm() {
    this.sub?.unsubscribe();
    this.fields = [];
    const group: any = {};
    const parsedData = this.parseInitialData();

    if (this.schema && this.schema.properties) {
      this.lastSchemaJson = JSON.stringify(this.schema);
      Object.keys(this.schema.properties).forEach(key => {
        const fieldConfig = this.schema.properties[key];
        this.fields.push({ key, config: fieldConfig });

        let initialValue: any = '';
        if (parsedData && parsedData[key] !== undefined && parsedData[key] !== null) {
          initialValue = parsedData[key];
        } else if (fieldConfig.type === 'boolean') {
          initialValue = false;
        }

        group[key] = new FormControl(initialValue, fieldConfig.required ? Validators.required : null);
      });
    }

    this.form = new FormGroup(group);

    this.sub = this.form.valueChanges.subscribe(val => {
      this.formChange.emit(val);
      this.emitSyncKeys();
    });

    // Emit initial values once after building
    if (Object.keys(group).length > 0) {
      this.formChange.emit(this.form.value);
      this.emitSyncKeys();
    }
  }

  getScopeBadge(scope?: string) {
    return getScopeBadgeInfo(scope);
  }

  getNormalizeMode(field: { key: string; config: any }): NormalizeInputMode {
    if (field?.config?.type !== 'string') return 'none';
    const scope = field?.config?.scope;
    if (scope === 'exporter' || scope === 'importer' || scope === 'deal_cert') {
      return 'code';
    }
    if (scope === 'commodity') {
      return 'sentence';
    }
    return 'none';
  }

  getFieldScopeBadge(field: { key: string; config: any }): { text: string; cssClass: string } | null {
    const scope = field?.config?.scope;
    if (scope === 'exporter' && !isFieldOwnedByFirmCountry(field.config, this.schema, this.firmCountry)) {
      return { text: 'Supplier Permit', cssClass: 'scope-spec' };
    }
    return getScopeBadgeInfo(scope);
  }

  isAutoFilled(key: string): boolean {
    if (!this.autoFilledKeys.includes(key)) return false;
    const raw = this.form.get(key)?.value;
    const curVal = raw === null || raw === undefined ? '' : String(raw).trim();
    const defVal = String(this.firmDefaults?.[key] || '').trim();
    return Boolean(curVal && defVal && curVal === defVal);
  }

  shouldShowSyncToggle(field: { key: string; config: any }): boolean {
    if (!field?.config?.firm_default_eligible) return false;
    if (!isFieldOwnedByFirmCountry(field.config, this.schema, this.firmCountry)) return false;
    const raw = this.form.get(field.key)?.value;
    const curVal = raw === null || raw === undefined ? '' : String(raw).trim();
    if (!curVal) return false;
    const existing = String(this.firmDefaults?.[field.key] || '').trim();
    return curVal !== existing;
  }

  hasExistingFirmDefault(key: string): boolean {
    return Boolean(String(this.firmDefaults?.[key] || '').trim());
  }

  isSyncChecked(key: string): boolean {
    if (key in this.userSyncToggles) {
      return this.userSyncToggles[key];
    }
    return !this.hasExistingFirmDefault(key);
  }

  onSyncToggle(key: string, event: Event): void {
    const checked = Boolean((event.target as HTMLInputElement)?.checked);
    this.userSyncToggles = { ...this.userSyncToggles, [key]: checked };
    this.syncTogglesChange.emit(this.userSyncToggles);
    this.emitSyncKeys();
  }

  private emitSyncKeys(): void {
    this.syncKeysChange.emit(
      computeDefaultSyncSelection(this.schema, this.form.value, this.firmDefaults, this.userSyncToggles, this.firmCountry)
    );
  }

  trackByKey(index: number, field: { key: string; config: any }): string {
    return field.key;
  }

  onSubmit() {
    if (this.form.valid) {
      console.log('Universal Form Payload:', this.form.value);
    }
  }
}
