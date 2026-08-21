import { Component, Input, Output, EventEmitter, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { finalize } from 'rxjs/operators';
import { ApiService } from '../../../../core/services/api.service';
import { ToastService } from '../../../../core/services/toast.service';

@Component({
  selector: 'app-activity-log',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './activity-log.component.html',
  styleUrls: ['./activity-log.component.css']
})
export class ActivityLogComponent implements OnInit {
  @Input() product!: any; // LeadProduct
  @Output() activityAdded = new EventEmitter<void>();

  // State
  activityPlatform = 'WhatsApp';
  activitySummary = '';
  activityRemarks = '';
  activityOccurredAt = this.getNowLocal();
  activityFollowUpDate = '';
  activityNextAction = '';
  isAddingActivity = false;
  isSuccessState = false;
  activityError = '';
  isDiaryExporting: boolean = false;

  activitySearchQuery = '';
  activityFilter = 'All';
  expandedActivities: Set<number> = new Set();
  
  isFormExpanded = false;
  showFollowUpFields = false;

  // Inline delete confirmation state
  deletingActivityId: number | null = null;

  constructor(private api: ApiService, private toast: ToastService) {}

  ngOnInit() {}

  getNowLocal(): string {
    const tzoffset = (new Date()).getTimezoneOffset() * 60000;
    const localISOTime = (new Date(Date.now() - tzoffset)).toISOString().slice(0, 16);
    return localISOTime;
  }

  getDaysSinceLastActivity(): number | null {
    if (!this.product || !this.product.activities || this.product.activities.length === 0) return null;
    const newestActivity = [...this.product.activities].sort((a, b) => {
      const da = new Date(a.occurred_at || a.created_at).getTime();
      const db = new Date(b.occurred_at || b.created_at).getTime();
      return db - da;
    })[0];
    const lastDate = new Date(newestActivity.occurred_at || newestActivity.created_at);
    const now = new Date();
    const diffTime = Math.abs(now.getTime() - lastDate.getTime());
    return Math.floor(diffTime / (1000 * 60 * 60 * 24));
  }

  isActivityStale(): boolean {
    const days = this.getDaysSinceLastActivity();
    return days !== null && days > 5;
  }

  quickLog(platform: string, summary?: string) {
    this.isFormExpanded = true;
    if (summary !== undefined) {
      this.activityPlatform = platform;
      this.activitySummary = summary;
    } else {
      const label = platform;
      if (label === 'Called buyer') {
        this.activityPlatform = 'Phone Call';
        this.activitySummary = 'Called buyer. ';
      } else if (label === 'Emailed buyer') {
        this.activityPlatform = 'Email';
        this.activitySummary = 'Sent email to buyer. ';
      } else if (label === 'WhatsApp') {
        this.activityPlatform = 'WhatsApp';
        this.activitySummary = 'WhatsApp conversation. ';
      } else if (label === 'Video call') {
        this.activityPlatform = 'Video Call (Zoom / Teams / Meet)';
        this.activitySummary = 'Video call with buyer. ';
      } else if (label === 'Internal note') {
        this.activityPlatform = 'Other';
        this.activitySummary = '';
      }
    }
    setTimeout(() => {
      const ta = document.getElementById('activitySummaryTextarea') as HTMLTextAreaElement;
      if (ta) {
        ta.focus();
        ta.setSelectionRange(ta.value.length, ta.value.length);
      }
    }, 50);
  }

  setOccurredAtShortcut(minutesAgo: number) {
    const d = new Date(Date.now() - minutesAgo * 60000);
    const tzoffset = d.getTimezoneOffset() * 60000;
    this.activityOccurredAt = (new Date(d.getTime() - tzoffset)).toISOString().slice(0, 16);
  }

  addActivity() {
    if (this.isAddingActivity) return;
    this.activityError = '';

    if (!this.activityPlatform) {
      this.activityError = 'Select where this interaction happened — WhatsApp, Email, Call, or another platform.';
      return;
    }

    if (!this.activitySummary?.trim() || this.activitySummary.trim().length < 5) {
      this.activityError = 'Summarize what happened in at least 5 characters — for example: "Sent RFQ to supplier" or "Confirmed pricing".';
      return;
    }

    if (!this.product?.id) {
      this.activityError = 'Product context is missing. Please reload the deal.';
      return;
    }

    this.isAddingActivity = true;

    const payload: any = {
      platform: this.activityPlatform,
      activity_type: 'Interaction',
      summary: this.activitySummary.trim(),
      remarks: this.activityRemarks.trim(),
      stage_id: this.product.pipeline_stage || 1,
      occurred_at: new Date(this.activityOccurredAt).toISOString(),
      next_action: this.activityNextAction.trim(),
      follow_up_date: this.activityFollowUpDate ? new Date(this.activityFollowUpDate).toISOString() : null
    };

    this.api.addDealActivity(this.product.id, payload).pipe(finalize(() => this.isAddingActivity = false)).subscribe({
      next: (newActivity: any) => {
        if (this.product.activities) {
          this.product.activities.unshift(newActivity);
        } else {
          this.product.activities = [newActivity];
        }
        
        // Brief success feedback state
        this.isSuccessState = true;
        
        // Clear forms
        this.activitySummary = '';
        this.activityRemarks = '';
        this.activityNextAction = '';
        this.activityFollowUpDate = '';
        this.activityOccurredAt = this.getNowLocal();
        this.showFollowUpFields = false;
        
        // Collapse form on success
        this.isFormExpanded = false;

        setTimeout(() => {
          this.isSuccessState = false;
        }, 1500);

        this.activityAdded.emit();
      },
      error: (err: any) => {
        console.error('Failed to log activity:', err);
        this.activityError = 'Activity could not be saved — please try again.';
        this.toast.error('Activity could not be saved — please try again.');
      }
    });
  }

  // --- Activity History Filter & Search ---

  getFilteredActivities() {
    if (!this.product || !this.product.activities) return [];
    
    let filtered = [...this.product.activities];

    if (this.activityFilter !== 'All') {
      if (this.activityFilter === 'System') {
        filtered = filtered.filter((e: any) => e.type === 'micro' || e.platform === 'System');
      } else {
        filtered = filtered.filter((e: any) => e.type !== 'micro' && e.platform === this.activityFilter);
      }
    }

    if (this.activitySearchQuery.trim()) {
      const q = this.activitySearchQuery.toLowerCase();
      filtered = filtered.filter((e: any) => 
        (e.summary && e.summary.toLowerCase().includes(q)) ||
        (e.remarks && e.remarks.toLowerCase().includes(q)) ||
        (e.platform && e.platform.toLowerCase().includes(q))
      );
    }

    return filtered.sort((a: any, b: any) => {
      const da = new Date(a.occurred_at || a.created_at).getTime();
      const db = new Date(b.occurred_at || b.created_at).getTime();
      return db - da;
    });
  }

  isSystemEntry(activity: any): boolean {
    return activity?.platform?.toUpperCase() === 'SYSTEM' || activity?.platform?.toUpperCase() === 'SYSTEM LOG' || activity?.type === 'micro';
  }

  toggleActivityExpand(activityId: number | undefined) {
    if (!activityId) return;
    if (this.expandedActivities.has(activityId)) {
      this.expandedActivities.delete(activityId);
    } else {
      this.expandedActivities.add(activityId);
    }
  }

  // --- Inline Delete Implementation ---
  confirmDelete(activityId: number | undefined, event: Event) {
    event.stopPropagation();
    if (!activityId) return;
    this.deletingActivityId = activityId;
  }

  cancelDelete(event: Event) {
    event.stopPropagation();
    this.deletingActivityId = null;
  }

  executeDelete(activityId: number | undefined, event: Event) {
    event.stopPropagation();
    if (!activityId) return;

    this.api.deleteDealActivity(activityId).subscribe({
      next: () => {
        if (this.product.activities) {
          this.product.activities = this.product.activities.filter((a: any) => a.id !== activityId);
        }
        this.deletingActivityId = null;
        this.toast.success('Activity deleted');
      },
      error: (err: any) => {
        console.error('Failed to delete activity:', err);
        this.deletingActivityId = null;
        this.toast.error('Could not delete activity');
      }
    });
  }

  exportDiaryPdf() {
    if (!this.product?.id) return;

    const token = localStorage.getItem('token');
    if (!token) {
      this.toast.error('You must be logged in to export. Please refresh the page.');
      return;
    }

    const url = 'http://localhost:8080/api/leads/products/' + this.product.id + '/diary';
    this.isDiaryExporting = true;

    fetch(url, {
      method: 'GET',
      headers: {
        'Authorization': 'Bearer ' + token,
        'Content-Type': 'application/json'
      }
    })
    .then(response => {
      if (response.status === 401) {
        throw new Error('Unauthorized — please log in again.');
      }
      if (response.status === 500) {
        throw new Error('Server error — PDF generation failed.');
      }
      if (!response.ok) {
        throw new Error('Request failed with status ' + response.status);
      }
      return response.blob();
    })
    .then(blob => {
      const productName = (this.product?.product_name || 'Deal').replace(/\s+/g, '_');
      const today = new Date().toISOString().split('T')[0];
      const filename = 'Revoxim_DealDiary_' + productName + '_' + today + '.pdf';
      const a = document.createElement('a');
      a.href = URL.createObjectURL(blob);
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(a.href);
      this.isDiaryExporting = false;
      this.toast.success('Deal diary PDF downloaded successfully.');
    })
    .catch(err => {
      console.error('Failed to export diary:', err);
      this.isDiaryExporting = false;
      this.toast.error('Could not export diary PDF: ' + err.message);
    });
  }
}
