import { Injectable, Inject, PLATFORM_ID } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { BehaviorSubject, Observable, tap, throwError } from 'rxjs';
import { Router } from '@angular/router';
import { isPlatformBrowser } from '@angular/common';

@Injectable({
  providedIn: 'root'
})
export class AuthService {
  private apiUrl = 'http://localhost:8080/api/auth';
  private tokenKey = 'revoxim_auth_token';
  private currentUserSubject = new BehaviorSubject<any>(null);
  private isBrowser: boolean;

  constructor(
    private http: HttpClient, 
    private router: Router,
    @Inject(PLATFORM_ID) platformId: Object
  ) {
    this.isBrowser = isPlatformBrowser(platformId);
    
    if (this.isBrowser) {
      const savedUser = localStorage.getItem('revoxim_user');
      if (savedUser) {
        this.currentUserSubject.next(JSON.parse(savedUser));
      }
    }
  }

  signUp(userData: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/signup`, userData, { withCredentials: true }).pipe(
      tap((res: any) => this.handleAuth(res))
    );
  }

  buyerSignUp(userData: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/buyer-signup`, userData, { withCredentials: true }).pipe(
      tap((res: any) => this.handleAuth(res))
    );
  }

  login(credentials: any): Observable<any> {
    return this.http.post(`${this.apiUrl}/login`, credentials, { withCredentials: true }).pipe(
      tap((res: any) => this.handleAuth(res))
    );
  }

  changePassword(data: { old_password: string; new_password: string }): Observable<any> {
    return this.http.put(`${this.apiUrl}/password`, data, { withCredentials: true });
  }

  refreshToken(): Observable<any> {
    const user = this.getCurrentUser();
    const userId = user?.id || user?.ID;
    if (!user || !userId) {
      return throwError(() => new Error('User not found'));
    }
    return this.http.post(`${this.apiUrl}/refresh`, { user_id: userId }, { withCredentials: true }).pipe(
      tap((res: any) => {
        if (this.isBrowser) {
          localStorage.setItem(this.tokenKey, res.token);
        }
      })
    );
  }

  logout(redirectUrl: string = '/auth') {
    this.http.post(`${this.apiUrl}/logout`, {}, { withCredentials: true }).subscribe({
      next: () => this.clearSession(redirectUrl),
      error: () => this.clearSession(redirectUrl)
    });
  }

  private clearSession(redirectUrl: string = '/auth') {
    if (this.isBrowser) {
      localStorage.removeItem(this.tokenKey);
      localStorage.removeItem('revoxim_user');
    }
    this.currentUserSubject.next(null);
    this.router.navigateByUrl(redirectUrl);
  }

  private handleAuth(res: any) {
    if (this.isBrowser) {
      localStorage.setItem(this.tokenKey, res.token);
      localStorage.setItem('revoxim_user', JSON.stringify(res.user));
    }
    this.currentUserSubject.next(res.user);
  }

  getToken(): string | null {
    if (this.isBrowser) {
      return localStorage.getItem(this.tokenKey);
    }
    return null;
  }

  isLoggedIn(): boolean {
    return !!this.getToken();
  }

  getCurrentUser(): any {
    return this.currentUserSubject.value;
  }

  getUserRole(): string {
    return this.getCurrentUser()?.role || '';
  }

  getFirmId(): number | null {
    return this.getCurrentUser()?.firm_id || null;
  }
}
