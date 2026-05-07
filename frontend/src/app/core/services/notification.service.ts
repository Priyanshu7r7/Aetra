import { Injectable, OnDestroy } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { BehaviorSubject, Observable, Subscription, timer } from 'rxjs';
import { catchError, map, switchMap } from 'rxjs/operators';
import { Notification, UnreadCountResponse } from '../models/notification.interface';

@Injectable({
  providedIn: 'root'
})
export class NotificationService implements OnDestroy {
  private apiUrl = 'http://localhost:8080/api/notifications';
  private unreadCountSubject = new BehaviorSubject<number>(0);
  public unreadCount$ = this.unreadCountSubject.asObservable();
  
  private pollingSub?: Subscription;

  constructor(private http: HttpClient) {
    this.startPolling();
  }

  ngOnDestroy() {
    this.stopPolling();
  }

  private startPolling() {
    // Poll unread count every 90 seconds
    this.pollingSub = timer(0, 90000).pipe(
      switchMap(() => this.getUnreadCount()),
      map(res => res.count),
      catchError(() => [this.unreadCountSubject.value])
    ).subscribe(count => {
      this.unreadCountSubject.next(count);
    });
  }

  private stopPolling() {
    this.pollingSub?.unsubscribe();
  }

  getNotifications(): Observable<Notification[]> {
    return this.http.get<Notification[]>(this.apiUrl);
  }

  getUnreadCount(): Observable<UnreadCountResponse> {
    return this.http.get<UnreadCountResponse>(`${this.apiUrl}/unread-count`);
  }

  markRead(id: number): Observable<any> {
    return this.http.patch(`${this.apiUrl}/${id}/read`, {}).pipe(
      map(res => {
        const currentCount = this.unreadCountSubject.value;
        if (currentCount > 0) {
          this.unreadCountSubject.next(currentCount - 1);
        }
        return res;
      })
    );
  }

  markAllRead(): Observable<any> {
    return this.http.patch(`${this.apiUrl}/read-all`, {}).pipe(
      map(res => {
        this.unreadCountSubject.next(0);
        return res;
      })
    );
  }

  // Refresh count manually
  refreshCount() {
    this.getUnreadCount().subscribe(res => {
      this.unreadCountSubject.next(res.count);
    });
  }
}
