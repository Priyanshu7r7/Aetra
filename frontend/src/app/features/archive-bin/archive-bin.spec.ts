import { ComponentFixture, TestBed } from '@angular/core/testing';

import { ArchiveBin } from './archive-bin';

describe('ArchiveBin', () => {
  let component: ArchiveBin;
  let fixture: ComponentFixture<ArchiveBin>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ArchiveBin],
    }).compileComponents();

    fixture = TestBed.createComponent(ArchiveBin);
    component = fixture.componentInstance;
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
