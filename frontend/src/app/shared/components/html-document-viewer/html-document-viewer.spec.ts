import { ComponentFixture, TestBed } from '@angular/core/testing';

import { HtmlDocumentViewer } from './html-document-viewer';

describe('HtmlDocumentViewer', () => {
  let component: HtmlDocumentViewer;
  let fixture: ComponentFixture<HtmlDocumentViewer>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [HtmlDocumentViewer],
    }).compileComponents();

    fixture = TestBed.createComponent(HtmlDocumentViewer);
    component = fixture.componentInstance;
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
