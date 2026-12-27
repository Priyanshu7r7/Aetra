import { Component, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormBuilder, FormGroup, Validators, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { finalize } from 'rxjs/operators';
import { AuthService } from '../../core/services/auth.service';

@Component({
  selector: 'app-buyer-auth',
  standalone: true,
  imports: [CommonModule, ReactiveFormsModule, RouterModule],
  templateUrl: './buyer-auth.html',
  styleUrls: ['./buyer-auth.css']
})
export class BuyerAuthComponent {
  signupForm: FormGroup;
  isLogin = false;
  returnUrl: string = '/';
  loading = false;
  error = '';

  constructor(
    private fb: FormBuilder,
    private route: ActivatedRoute,
    private router: Router,
    private authService: AuthService,
    private cdr: ChangeDetectorRef
  ) {
    this.signupForm = this.fb.group({
      name: ['', Validators.required],
      email: ['', [Validators.required, Validators.email]],
      company_name: ['', Validators.required],
      country: ['', Validators.required],
      password: ['', [Validators.required, Validators.minLength(6)]]
    });

    this.route.queryParams.subscribe(params => {
      if (params['returnUrl']) {
        this.returnUrl = params['returnUrl'];
      }
      if (params['mode'] === 'login') {
        this.isLogin = true;
        this.updateValidators();
      } else if (params['mode'] === 'signup') {
        this.isLogin = false;
        this.updateValidators();
      }
      this.cdr.detectChanges();
    });
  }

  private updateValidators() {
    if (this.isLogin) {
      this.signupForm.get('name')?.clearValidators();
      this.signupForm.get('company_name')?.clearValidators();
      this.signupForm.get('country')?.clearValidators();
    } else {
      this.signupForm.get('name')?.setValidators(Validators.required);
      this.signupForm.get('company_name')?.setValidators(Validators.required);
      this.signupForm.get('country')?.setValidators(Validators.required);
    }
    this.signupForm.get('name')?.updateValueAndValidity();
    this.signupForm.get('company_name')?.updateValueAndValidity();
    this.signupForm.get('country')?.updateValueAndValidity();
  }

  toggleMode() {
    const currentEmail = this.signupForm.get('email')?.value || '';
    const currentPassword = this.signupForm.get('password')?.value || '';

    this.isLogin = !this.isLogin;
    this.error = '';
    this.loading = false;

    this.updateValidators();

    // Preserve already typed email and password
    this.signupForm.patchValue({
      email: currentEmail,
      password: currentPassword
    });

    this.cdr.detectChanges();
  }

  onSubmit() {
    if (this.signupForm.invalid) {
      this.signupForm.markAllAsTouched();
      this.cdr.detectChanges();
      return;
    }

    this.loading = true;
    this.error = '';
    this.cdr.detectChanges();

    const email = (this.signupForm.value.email || '').trim();
    const password = this.signupForm.value.password || '';

    const req$ = this.isLogin
      ? this.authService.login({ email, password })
      : this.authService.buyerSignUp({
          name: (this.signupForm.value.name || '').trim(),
          email,
          password,
          company_name: (this.signupForm.value.company_name || '').trim(),
          country: (this.signupForm.value.country || '').trim()
        });

    req$.pipe(
      finalize(() => {
        this.loading = false;
        this.cdr.detectChanges();
      })
    ).subscribe({
      next: () => {
        const dest = this.returnUrl || '/';
        this.router.navigateByUrl(dest).catch(() => {
          this.router.navigate(['/']);
        });
      },
      error: (err: any) => {
        let msg = 'Authentication failed. Please try again.';
        if (err.error?.error) {
          msg = err.error.error;
        } else if (typeof err.error === 'string' && err.error.length < 150) {
          msg = err.error;
        } else if (err.status === 401) {
          msg = this.isLogin
            ? 'Invalid email or password. If you do not have an account yet, click "Create one" below.'
            : 'Authentication failed. Please try again.';
        } else if (err.status === 409) {
          msg = 'An account with this email already exists. Please switch to Sign in.';
        } else if (err.status === 0) {
          msg = 'Unable to connect to the server. Please check your network connection.';
        }
        this.error = msg;
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }
}
