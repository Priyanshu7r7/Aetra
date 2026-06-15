import { Component, Input } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-ship-loader',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './ship-loader.component.html',
  styleUrls: ['./ship-loader.component.css']
})
export class ShipLoaderComponent {
  @Input() message: string = 'Loading...';
  @Input() size: 'sm' | 'md' | 'lg' = 'md';
}
