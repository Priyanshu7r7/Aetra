import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-dangerous-goods-declaration-preview',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './dangerous-goods-declaration-preview.html',
  styleUrl: './dangerous-goods-declaration-preview.css',
})
export class DangerousGoodsDeclarationPreview extends BaseDocumentPreviewComponent {}

