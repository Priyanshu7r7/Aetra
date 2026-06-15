import { Component, Input, OnInit, OnChanges, SimpleChanges, Output, EventEmitter } from '@angular/core';
import { FormGroup, FormControl, Validators, ReactiveFormsModule } from '@angular/forms';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-universal-form',
  standalone: true,
  imports: [CommonModule, ReactiveFormsModule],
  templateUrl: './universal-form.component.html',
  styleUrls: ['./universal-form.component.css']
})
export class UniversalFormComponent implements OnInit, OnChanges {
  @Input() schema: any = null; // The JSON schema from the Go backend
  @Input() initialData: any = null;
  @Output() formChange = new EventEmitter<any>();

  form: FormGroup = new FormGroup({});
  fields: { key: string, config: any }[] = [];

  ngOnInit() {
    this.buildForm();
  }

  ngOnChanges(changes: SimpleChanges) {
    if (changes['schema'] && !changes['schema'].isFirstChange()) {
      this.buildForm();
    }
  }

  private buildForm() {
    this.fields = [];
    const group: any = {};

    if (this.schema && this.schema.properties) {
      Object.keys(this.schema.properties).forEach(key => {
        const fieldConfig = this.schema.properties[key];
        this.fields.push({ key, config: fieldConfig });
        
        const initialValue = this.initialData ? this.initialData[key] : '';
        group[key] = new FormControl(initialValue, fieldConfig.required ? Validators.required : null);
      });
    }

    this.form = new FormGroup(group);
    
    this.form.valueChanges.subscribe(val => {
      this.formChange.emit(val);
    });

    // Emit initial values
    if (Object.keys(group).length > 0) {
      setTimeout(() => this.formChange.emit(this.form.value), 0);
    }
  }

  onSubmit() {
    if (this.form.valid) {
      console.log('Universal Form Payload:', this.form.value);
    }
  }
}
