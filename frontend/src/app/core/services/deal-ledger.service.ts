import { Injectable } from '@angular/core';
import { HttpClient, HttpHeaders } from '@angular/common/http';
import { Observable } from 'rxjs';
import { AuthService } from './auth.service';
import { ApiService } from './api.service';
import {
  CommitmentAlertItem,
  DealCommitment,
  DealLedgerEvent,
  DealNoteEntry,
  LedgerCursorPage,
  NoteCategory,
} from '../models/deal-ledger.interface';

export interface CreateCommsInput {
  platform: string;
  activity_type?: string;
  direction?: 'OUTBOUND' | 'INBOUND';
  outcome?: string;
  counterparty_contact?: string;
  summary: string;
  remarks?: string;
  buyer_response?: string;
  next_action?: string;
  follow_up_date?: string | null;
  stage_id?: number;
  occurred_at?: string;
  evidence?: File | null;
}

@Injectable({
  providedIn: 'root',
})
export class DealLedgerService {
  constructor(
    private http: HttpClient,
    private authService: AuthService,
    private apiService: ApiService
  ) {}

  private get apiUrl(): string {
    return this.apiService.apiUrl;
  }

  private authHeaders(): HttpHeaders {
    return new HttpHeaders({ Authorization: `Bearer ${this.authService.getToken()}` });
  }

  getLedger(productId: number, cursor = 0, limit = 30): Observable<LedgerCursorPage> {
    return this.http.get<LedgerCursorPage>(
      `${this.apiUrl}/leads/products/${productId}/ledger?cursor=${cursor}&limit=${limit}`,
      { headers: this.authHeaders() }
    );
  }

  addCommsActivity(productId: number, input: CreateCommsInput): Observable<DealLedgerEvent> {
    if (input.evidence) {
      const fd = new FormData();
      fd.append('platform', input.platform);
      if (input.activity_type) fd.append('activity_type', input.activity_type);
      if (input.direction) fd.append('direction', input.direction);
      if (input.outcome) fd.append('outcome', input.outcome);
      if (input.counterparty_contact) fd.append('counterparty_contact', input.counterparty_contact);
      fd.append('summary', input.summary);
      if (input.remarks) fd.append('remarks', input.remarks);
      if (input.buyer_response) fd.append('buyer_response', input.buyer_response);
      if (input.next_action) fd.append('next_action', input.next_action);
      if (input.follow_up_date) fd.append('follow_up_date', input.follow_up_date);
      if (input.stage_id) fd.append('stage_id', String(input.stage_id));
      if (input.occurred_at) fd.append('occurred_at', input.occurred_at);
      fd.append('evidence', input.evidence);
      return this.http.post<DealLedgerEvent>(
        `${this.apiUrl}/leads/products/${productId}/activities`,
        fd,
        { headers: this.authHeaders() }
      );
    }

    return this.http.post<DealLedgerEvent>(
      `${this.apiUrl}/leads/products/${productId}/activities`,
      input,
      { headers: this.authHeaders() }
    );
  }

  amendActivity(
    activityId: number,
    payload: { summary: string; remarks?: string; buyer_response?: string }
  ): Observable<DealLedgerEvent> {
    return this.http.post<DealLedgerEvent>(
      `${this.apiUrl}/leads/activities/${activityId}/amend`,
      payload,
      { headers: this.authHeaders() }
    );
  }

  retractActivity(activityId: number, reason: string): Observable<DealLedgerEvent> {
    const q = encodeURIComponent(reason || 'Retracted by user');
    return this.http.delete<DealLedgerEvent>(
      `${this.apiUrl}/leads/activities/${activityId}?reason=${q}`,
      { headers: this.authHeaders() }
    );
  }

  downloadEvidence(activityId: number): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/leads/activities/${activityId}/evidence`, {
      headers: this.authHeaders(),
      responseType: 'blob',
    });
  }

  createNote(
    productId: number,
    payload: { category: NoteCategory; body: string; is_pinned: boolean; visibility?: string }
  ): Observable<DealNoteEntry> {
    return this.http.post<DealNoteEntry>(
      `${this.apiUrl}/leads/products/${productId}/notes`,
      payload,
      { headers: this.authHeaders() }
    );
  }

  updateNote(
    noteId: number,
    payload: { category: NoteCategory; body: string; is_pinned: boolean; version: number; visibility?: string }
  ): Observable<DealNoteEntry> {
    return this.http.patch<DealNoteEntry>(
      `${this.apiUrl}/leads/notes/${noteId}`,
      payload,
      { headers: this.authHeaders() }
    );
  }

  deleteNote(noteId: number): Observable<void> {
    return this.http.delete<void>(`${this.apiUrl}/leads/notes/${noteId}`, {
      headers: this.authHeaders(),
    });
  }

  getGlobalCommitmentAlerts(): Observable<CommitmentAlertItem[]> {
    return this.http.get<CommitmentAlertItem[]>(`${this.apiUrl}/leads/commitments/alerts`, {
      headers: this.authHeaders(),
    });
  }

  createCommitment(
    productId: number,
    payload: { title: string; due_at: string }
  ): Observable<DealCommitment> {
    return this.http.post<DealCommitment>(
      `${this.apiUrl}/leads/products/${productId}/commitments`,
      payload,
      { headers: this.authHeaders() }
    );
  }

  updateCommitmentStatus(commitmentId: number, status: 'OPEN' | 'DONE' | 'CANCELLED'): Observable<DealCommitment> {
    return this.http.patch<DealCommitment>(
      `${this.apiUrl}/leads/commitments/${commitmentId}`,
      { status },
      { headers: this.authHeaders() }
    );
  }

  snoozeCommitment(commitmentId: number, opts: { snooze_minutes?: number; due_at?: string }): Observable<DealCommitment> {
    return this.http.patch<DealCommitment>(
      `${this.apiUrl}/leads/commitments/${commitmentId}`,
      opts,
      { headers: this.authHeaders() }
    );
  }

  exportAuditPack(productId: number, mode: 'external' | 'internal'): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/leads/products/${productId}/diary?mode=${mode}`, {
      headers: this.authHeaders(),
      responseType: 'blob',
    });
  }
}
