import { Component, Input, Output, EventEmitter, OnInit, OnDestroy, ViewEncapsulation, ViewChild, ElementRef, AfterViewInit, OnChanges, ChangeDetectorRef } from '@angular/core';
import { Subject, Subscription } from 'rxjs';
import { debounceTime } from 'rxjs/operators';
import { CommonModule } from '@angular/common';
import { SpaClauseService, SpaClauseOverride } from '../../../core/services/spa-clause.service';
import { ClauseLibraryService } from '../../../core/services/clause-library.service';
import { Editor } from '@tiptap/core';
import StarterKit from '@tiptap/starter-kit';
import TextAlign from '@tiptap/extension-text-align';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';

@Component({
  selector: 'app-spa-clause-block',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './spa-clause-block.component.html',
  styleUrls: ['./spa-clause-block.component.css'],
  encapsulation: ViewEncapsulation.None
})
export class SpaClauseBlockComponent implements OnInit, OnDestroy, AfterViewInit, OnChanges {
  @Input() clauseKey!: string;
  @Input() clauseTitle!: string;
  @Input() dealId!: number;
  @Input() productId!: number;
  @Input() isDraft: boolean = false;
  @Input() isGlobalEditMode: boolean = false;
  
  @Input() currentOverride: SpaClauseOverride | null = null;
  @Output() overrideChanged = new EventEmitter<void>();

  @ViewChild('defaultContentRef', { static: false }) defaultContentRef!: ElementRef;

  isEditing = false;
  editor: Editor | null = null;
  saveStatus: '' | 'saving' | 'saved' = '';
  hasPendingChanges = false;
  autoSaveSubject = new Subject<string>();
  autoSaveSub!: Subscription;
  evaluatedDefaultHtml: string = '';
  safeDisplayHtml: SafeHtml = '';

  constructor(
    private spaClauseService: SpaClauseService,
    private clauseLibraryService: ClauseLibraryService,
    private sanitizer: DomSanitizer,
    private cdr: ChangeDetectorRef
  ) {}

  ngOnInit() {
    this.updateDisplayHtml();
    this.autoSaveSub = this.autoSaveSubject.pipe(debounceTime(1500)).subscribe(content => {
      this.performSave(content, false);
    });
  }

  ngOnChanges(changes: any) {
    if (changes['currentOverride']) {
      this.updateDisplayHtml();
    }
  }

  ngAfterViewInit() {
    // Capture the evaluated HTML from Angular's projection
    if (this.defaultContentRef) {
      // Small timeout to ensure Angular interpolation finishes before we read it
      setTimeout(() => {
        this.evaluatedDefaultHtml = this.defaultContentRef.nativeElement.innerHTML;
        this.updateDisplayHtml();
      }, 0);
    }
  }

  ngOnDestroy() {
    this.destroyEditor();
    if (this.autoSaveSub) {
      this.autoSaveSub.unsubscribe();
    }
  }

  get isCustom(): boolean {
    return !!this.currentOverride && !this.currentOverride.is_default;
  }

  onBlockClick() {
    if (this.isDraft && this.isGlobalEditMode && !this.isEditing) {
      this.startEditing();
    }
  }

  updateTitle(event: any) {
    this.clauseTitle = event.target.value;
  }

  updateDisplayHtml() {
    const html = this.currentOverride ? this.currentOverride.content_html : this.evaluatedDefaultHtml;
    this.safeDisplayHtml = this.sanitizer.bypassSecurityTrustHtml(html || '');
    this.cdr.detectChanges();
  }

  startEditing() {
    this.isEditing = true;
    
    // If not custom, we initialize editor with the evaluated default html
    const content = this.isCustom ? this.currentOverride!.content_html : this.evaluatedDefaultHtml;
    
    // Defer initialization to next tick so DOM elements exist
    setTimeout(() => {
      this.initEditor(content);
    }, 0);
  }


  initEditor(content: string) {
    this.editor = new Editor({
      element: document.querySelector(`#tiptap-${this.clauseKey}`) as HTMLElement,
      extensions: [
        StarterKit,
        TextAlign.configure({ types: ['heading', 'paragraph'] }),
      ],
      content: content,
      onUpdate: ({ editor }) => {
        this.saveStatus = 'saving';
        this.hasPendingChanges = true;
        this.cdr.detectChanges();
        this.autoSaveSubject.next(editor.getHTML());
      }
    });
  }

  closeEditor() {
    if (this.hasPendingChanges && this.editor) {
      this.performSave(this.editor.getHTML(), true);
    } else {
      this.isEditing = false;
      this.destroyEditor();
      this.overrideChanged.emit();
    }
  }

  performSave(content: string, isClosing: boolean) {
    this.saveStatus = 'saving';
    this.cdr.detectChanges();
    
    this.spaClauseService.upsertOverride(this.dealId, this.productId, this.clauseKey, {
      clause_title: this.clauseTitle,
      content_html: content,
      is_default: false
    }).subscribe({
      next: (res) => {
        this.currentOverride = res;
        this.saveStatus = 'saved';
        this.hasPendingChanges = false;
        
        if (isClosing) {
          this.isEditing = false;
          this.destroyEditor();
          this.overrideChanged.emit();
        } else {
          setTimeout(() => {
            if (this.saveStatus === 'saved') {
              this.saveStatus = '';
              this.cdr.detectChanges();
            }
          }, 2000);
        }
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Error saving clause', err);
        this.saveStatus = '';
        if (isClosing) {
          this.isEditing = false;
          this.destroyEditor();
          this.overrideChanged.emit();
          alert('Warning: Failed to save changes to server. Please check your connection.');
        }
        this.cdr.detectChanges();
      }
    });
  }

  resetToDefault() {
    if (!confirm('Are you sure you want to reset this clause to the default text? All custom edits will be lost.')) return;

    this.spaClauseService.deleteOverride(this.dealId, this.productId, this.clauseKey).subscribe({
      next: () => {
        this.currentOverride = null;
        this.overrideChanged.emit();
      },
      error: (err) => {
        console.error('Failed to reset override', err);
        alert('Failed to reset clause.');
      }
    });
  }

  deleteCustomClause() {
    if (!confirm('Are you sure you want to completely delete this custom clause?')) return;

    this.spaClauseService.deleteOverride(this.dealId, this.productId, this.clauseKey).subscribe({
      next: () => {
        this.currentOverride = null;
        this.overrideChanged.emit();
      },
      error: (err) => {
        console.error('Failed to delete custom clause', err);
        alert('Failed to delete clause.');
      }
    });
  }

  saveToLibrary() {
    if (!this.editor) return;
    
    const title = prompt('Enter a title for this clause to save it to your Firm Library:', this.clauseTitle);
    if (!title) return;
    
    const category = prompt('Enter a category for this clause (e.g., Compliance, Payment, Delivery):', 'Custom');

    const html = this.editor.getHTML();
    
    this.clauseLibraryService.createClause({
      clause_title: title,
      content_html: html,
      category: category || 'General'
    }).subscribe({
      next: () => {
        alert('Clause saved to library successfully!');
      },
      error: (err) => {
        console.error('Failed to save clause to library', err);
        alert(err?.error?.error || 'Failed to save clause to library.');
      }
    });
  }

  private destroyEditor() {
    if (this.editor) {
      try {
        this.editor.destroy();
      } catch (e) {
        console.error('Tiptap destroy error:', e);
      }
      this.editor = null;
    }
  }
}
