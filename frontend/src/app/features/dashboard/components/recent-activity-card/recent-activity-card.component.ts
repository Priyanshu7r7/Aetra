import { Component, Input, OnChanges, OnInit, SimpleChanges, ChangeDetectorRef, NgZone } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { ApiService } from '../../../../core/services/api.service';
import { AuthService } from '../../../../core/services/auth.service';
import { buildDealRoute } from '../../../../core/utils/route.util';
import { formatDealCode } from '../../../../core/utils/deal-format.util';
import { formatOwnerRole } from '../../dashboard.util';

export type ActivityCategory = 'all' | 'edits' | 'docs' | 'stages' | 'approvals' | 'ownership';

export interface ActivityDiffPreview {
  field: string;
  label: string;
  old: string;
  new: string;
}

export interface ActivityFourEyesMeta {
  approval_id: number;
  entity_type: string;
  decision: string;
  maker_user_id: number;
  maker_name: string;
  maker_role?: string;
  checker_name: string;
  checker_role?: string;
  reason?: string;
}

export interface ActivityActorOption {
  id: number;
  name: string;
  role?: string;
}

export interface ActivityFeedItem {
  id: number;
  product_id: number;
  product_public_id?: string;
  deal_number?: number;
  product_name: string;
  lead_id: number;
  lead_public_id?: string;
  buyer_name: string;
  event_class: string;
  activity_type: string;
  platform: string;
  outcome: string;
  actor_user_id: number;
  actor_name: string;
  actor_role?: string;
  summary: string;
  diffs?: ActivityDiffPreview[];
  extra_diffs_count?: number;
  four_eyes?: ActivityFourEyesMeta;
  approval_id?: number;
  recorded_at: string;
}

@Component({
  selector: 'app-recent-activity-card',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './recent-activity-card.component.html',
  styleUrls: ['./recent-activity-card.component.css'],
})
export class RecentActivityCardComponent implements OnInit, OnChanges {
  @Input() actorFilter = '';
  @Input() isCostsRestricted = false;

  readonly tabs: { key: ActivityCategory; label: string }[] = [
    { key: 'all', label: 'All' },
    { key: 'edits', label: 'Edits' },
    { key: 'docs', label: 'Docs' },
    { key: 'stages', label: 'Stages' },
    { key: 'approvals', label: 'Approvals' },
    { key: 'ownership', label: 'Ownership' },
  ];

  category: ActivityCategory = 'all';
  selectedActorId = '';
  items: ActivityFeedItem[] = [];
  actors: ActivityActorOption[] = [];
  nextCursor: { before_ts: string; before_id: number } | null = null;
  hasMore = false;
  loading = false;
  loadingMore = false;
  error = '';

  constructor(
    private api: ApiService,
    private authService: AuthService,
    private router: Router,
    private cdr: ChangeDetectorRef,
    private zone: NgZone
  ) {}

  ngOnInit(): void {
    this.selectedActorId = this.actorFilter || '';
    this.fetchPage(true);
  }

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['actorFilter'] && !changes['actorFilter'].firstChange) {
      this.selectedActorId = this.actorFilter || '';
      this.fetchPage(true);
    }
  }

  setCategory(cat: ActivityCategory): void {
    if (this.category === cat) return;
    this.category = cat;
    this.fetchPage(true);
  }

  onActorChange(actorId: string): void {
    this.selectedActorId = actorId;
    this.fetchPage(true);
  }

  refresh(): void {
    this.fetchPage(true);
  }

  loadMore(): void {
    if (!this.hasMore || !this.nextCursor || this.loadingMore) return;
    this.fetchPage(false);
  }

  private fetchPage(reset: boolean): void {
    if (reset) {
      this.loading = true;
      this.error = '';
    } else {
      this.loadingMore = true;
    }

    this.api.getRecentTeamActivity({
      category: this.category,
      actorUserId: this.selectedActorId || undefined,
      beforeTs: !reset ? this.nextCursor?.before_ts : undefined,
      beforeId: !reset ? this.nextCursor?.before_id : undefined,
      limit: 12,
    }).subscribe({
      next: (res: any) => {
        this.zone.run(() => {
          const batch: ActivityFeedItem[] = Array.isArray(res?.items) ? res.items : [];
          this.items = reset ? batch : [...this.items, ...batch];
          if (reset && !this.selectedActorId) {
            this.actors = Array.isArray(res?.actors) ? res.actors : [];
          } else if (Array.isArray(res?.actors)) {
            const seen = new Set(this.actors.map((a) => a.id));
            for (const a of res.actors) {
              if (!seen.has(a.id)) {
                seen.add(a.id);
                this.actors.push(a);
              }
            }
          }
          this.nextCursor = res?.next_cursor || null;
          this.hasMore = Boolean(res?.has_more && this.nextCursor);
          this.loading = false;
          this.loadingMore = false;
          this.cdr.detectChanges();
        });
      },
      error: () => {
        this.zone.run(() => {
          this.error = 'Failed to load recent team activity.';
          this.loading = false;
          this.loadingMore = false;
          this.cdr.detectChanges();
        });
      },
    });
  }

  dealCode(item: ActivityFeedItem): string {
    return formatDealCode(item, item.product_id);
  }

  roleLabel(role?: string): string {
    return formatOwnerRole(role);
  }

  badgeClass(item: ActivityFeedItem): string {
    if (item.four_eyes) {
      const dec = (item.four_eyes.decision || '').toUpperCase();
      if (dec === 'REJECTED' || dec === 'RETURNED') return 'tag-critical';
      return 'tag-warn';
    }
    if (item.activity_type === 'Document Deleted') return 'tag-critical';
    if (item.activity_type === 'Document Finalized') return 'tag-warn';
    if (item.event_class === 'MILESTONE') return 'tag-warn';
    return 'tag-stone';
  }

  badgeText(item: ActivityFeedItem): string {
    if (item.four_eyes) {
      return item.four_eyes.decision || 'APPROVAL';
    }
    if (item.event_class === 'MILESTONE') return 'STAGE';
    if (item.activity_type === 'Document Generated') return 'DOC';
    if (item.activity_type === 'Document Finalized') return 'FINAL';
    if (item.activity_type === 'Document Edited') return 'DOC EDIT';
    if (item.activity_type === 'Document Deleted') return 'REMOVED';
    if (item.activity_type === 'Intelligence Unlock' || item.activity_type === 'Intelligence Refresh') return 'INTEL';
    if (item.activity_type === 'Tariff Applied to P&L') return 'TARIFF';
    if (item.activity_type === 'Tariff Snapshot') return 'SNAPSHOT';
    if (item.activity_type === 'Advisory Verification') return 'ADVISORY';
    if (item.activity_type === 'Manual Screening' || item.activity_type === 'Sanctions Screening') return 'SCREENING';
    if (item.activity_type === 'Ownership') return 'OWNER';
    if (item.activity_type === 'Terms Revision') return 'TERMS';
    if (item.activity_type === 'Field Revision') return 'EDIT';
    return item.activity_type || 'UPDATE';
  }

  actorDisplay(name: string, role?: string): string {
    const clean = String(name || '').trim() || 'System';
    const rl = formatOwnerRole(role);
    return rl ? `${clean} (${rl})` : clean;
  }

  actorOptionLabel(a: ActivityActorOption): string {
    const rl = formatOwnerRole(a.role);
    return rl ? `${a.name} · ${rl}` : a.name;
  }

  timeAgo(iso: string): string {
    const dt = new Date(iso);
    const ts = dt.getTime();
    if (Number.isNaN(ts) || dt.getUTCFullYear() < 2000) return '—';
    const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
    if (diffSec < 60) return 'just now';
    const mins = Math.floor(diffSec / 60);
    if (mins < 60) return `${mins}m ago`;
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return `${hrs}h ago`;
    const days = Math.floor(hrs / 24);
    if (days < 7) return `${days}d ago`;
    return new Date(iso).toLocaleDateString('en-US', { day: 'numeric', month: 'short' });
  }

  openItem(item: ActivityFeedItem): void {
    if (item.approval_id && item.four_eyes) {
      this.router.navigate(['/firm/approvals'], { queryParams: { id: item.approval_id } });
      return;
    }
    const role = this.authService.getUserRole();
    const leadRef = item.lead_public_id || item.lead_id;
    const dealRef = item.product_public_id || item.product_id;
    this.router.navigate(buildDealRoute(leadRef, dealRef, role), { queryParams: { tab: 'activity' } });
  }
}
