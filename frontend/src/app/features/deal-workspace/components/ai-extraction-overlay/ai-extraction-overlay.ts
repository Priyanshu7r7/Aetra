import { Component, Input, Output, EventEmitter, OnChanges, SimpleChanges, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-ai-extraction-overlay',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './ai-extraction-overlay.html',
  styleUrls: ['./ai-extraction-overlay.css']
})
export class AiExtractionOverlayComponent implements OnChanges {
  constructor(private cdr: ChangeDetectorRef) {}
  @Input() isOpen: boolean = false;
  @Input() documentName: string = 'Document';
  @Input() backendComplete: boolean = false;
  @Output() complete = new EventEmitter<void>();

  steps = [
    { text: 'Authenticating document format...', delay: 600 },
    { text: 'Executing OCR & Vision scanning...', delay: 1200 },
    { text: 'Extracting logistics key-value pairs...', delay: 1500 },
    { text: 'Running confidence validation...', delay: 800 }
  ];

  currentStepIndex: number = 0;
  isFinished: boolean = false;

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['isOpen'] && changes['isOpen'].currentValue === true) {
      this.startExtractionSequence();
    } else if (changes['isOpen'] && changes['isOpen'].currentValue === false) {
      this.reset();
    }
  }

  private reset() {
    this.currentStepIndex = 0;
    this.isFinished = false;
  }

  private async startExtractionSequence() {
    this.reset();
    
    for (let i = 0; i < this.steps.length; i++) {
      this.currentStepIndex = i;
      this.cdr.detectChanges();
      
      // If it's the last step, we wait until backendComplete is true
      if (i === this.steps.length - 1) {
        // Minimum delay for the last step
        await this.sleep(this.steps[i].delay);
        
        // Wait until backend says it's done
        while (!this.backendComplete && this.isOpen) {
          await this.sleep(200);
        }
      } else {
        await this.sleep(this.steps[i].delay);
      }
    }

    // Only proceed if still open
    if (!this.isOpen) return;

    // Finished sequence
    this.isFinished = true;
    this.cdr.detectChanges();
    
    // Hold the success state briefly before emitting complete
    await this.sleep(800);
    this.complete.emit();
  }

  private sleep(ms: number): Promise<void> {
    return new Promise(resolve => setTimeout(resolve, ms));
  }
}
