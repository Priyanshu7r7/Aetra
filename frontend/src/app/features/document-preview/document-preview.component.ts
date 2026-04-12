import { Component, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { DOCUMENT_CATALOG, TradeDocument } from '../../core/constants/document-masterclass.constants';

@Component({
  selector: 'app-document-preview',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './document-preview.component.html',
  styleUrl: './document-preview.component.css'
})
export class DocumentPreviewComponent implements OnInit {
  doc: TradeDocument | null = null;
  zoomLevel = 85;

  constructor(
    private route: ActivatedRoute,
    private router: Router
  ) {}

  ngOnInit(): void {
    this.route.params.subscribe(params => {
      const id = params['id'];
      if (id) {
        this.doc = DOCUMENT_CATALOG.find(d => d.abbr === id || d.id === id) || null;
      }
    });
  }

  goBack(): void {
    if (window.history.length > 1) { window.history.back(); }
    else { this.router.navigate(['/']); }
  }

  changeZoom(delta: number): void {
    this.zoomLevel = Math.min(Math.max(this.zoomLevel + delta, 40), 200);
  }

  printDoc(): void { window.print(); }
}
