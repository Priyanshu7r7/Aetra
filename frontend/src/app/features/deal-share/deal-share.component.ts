import { Component, OnInit, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, RouterModule } from '@angular/router';
import { ApiService } from '../../core/services/api.service';
import { PIPELINE_STAGES } from '../../core/constants/pipeline.constants';

@Component({
  selector: 'app-deal-share',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './deal-share.component.html',
  styleUrls: ['./deal-share.css']
})
export class DealShareComponent implements OnInit {
  token: string | null = null;
  deal: any = null;
  loading = true;
  error: string | null = null;
  pipelineStages = PIPELINE_STAGES;

  constructor(
    private route: ActivatedRoute,
    private api: ApiService,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit() {
    this.token = this.route.snapshot.paramMap.get('token');
    if (this.token) {
      this.fetchSharedDeal();
    } else {
      this.error = "This deal status link is no longer valid.";
      this.loading = false;
    }
  }

  fetchSharedDeal() {
    if (!this.token) return;
    this.api.getSharedDeal(this.token).subscribe({
      next: (res) => {
        this.deal = res;
        this.loading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        this.error = err.error?.error || "This deal status link is no longer valid.";
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }

  isPhaseCompleted(stageId: number): boolean {
    if (!this.deal || !this.deal.completed_phases) return false;
    return this.deal.completed_phases.some((p: any) => p.stage_id === stageId);
  }

  getCompletedAt(stageId: number): string | null {
    if (!this.deal || !this.deal.completed_phases) return null;
    const phase = this.deal.completed_phases.find((p: any) => p.stage_id === stageId);
    return phase ? phase.completed_at : null;
  }
}
