import { ComponentFixture, TestBed } from '@angular/core/testing';

import { ShipmentTimeline } from './shipment-timeline';

describe('ShipmentTimeline', () => {
  let component: ShipmentTimeline;
  let fixture: ComponentFixture<ShipmentTimeline>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ShipmentTimeline],
    }).compileComponents();

    fixture = TestBed.createComponent(ShipmentTimeline);
    component = fixture.componentInstance;
    await fixture.whenStable();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });
});
