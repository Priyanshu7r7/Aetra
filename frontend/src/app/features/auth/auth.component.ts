import { Component, ElementRef, ViewChild, AfterViewInit, Inject, PLATFORM_ID, OnDestroy, HostListener, ChangeDetectorRef } from '@angular/core';
import { CommonModule, isPlatformBrowser } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';
import * as THREE from 'three';

// Mock Data for Secure Exim Sea Routes (Shipping Arcs)
const ARC_DATA = [
  { startLat: 31.2304, startLng: 121.4737, endLat: 34.0522, endLng: -118.2437, startColor: 'rgba(255, 120, 0, 0.9)', endColor: 'rgba(0, 242, 255, 0.9)' },
  { startLat: 51.9225, startLng: 4.4791, endLat: 40.7128, endLng: -74.0060, startColor: 'rgba(255, 120, 0, 0.9)', endColor: 'rgba(0, 242, 255, 0.9)' },
  { startLat: -23.5505, startLng: -46.6333, endLat: 22.3193, endLng: 114.1694, startColor: 'rgba(255, 120, 0, 0.9)', endColor: 'rgba(255, 184, 0, 0.9)' },
  { startLat: 1.3521, startLng: 103.8198, endLat: 51.5074, endLng: -0.1278, startColor: 'rgba(255, 120, 0, 0.9)', endColor: 'rgba(0, 242, 255, 0.9)' },
  { startLat: 25.2048, startLng: 55.2708, endLat: 35.6762, endLng: 139.6503, startColor: 'rgba(255, 120, 0, 0.9)', endColor: 'rgba(0, 242, 255, 0.9)' }
];

// Mock Data for Global Hubs (Rings)
const HUB_DATA = [
  { lat: 31.2304, lng: 121.4737, size: 1.5, color: '#00f2ff' },
  { lat: 40.7128, lng: -74.0060, size: 1.5, color: '#00f2ff' },
  { lat: 51.9225, lng: 4.4791, size: 2, color: '#ffb800' },
  { lat: 1.3521, lng: 103.8198, size: 1.5, color: '#00f2ff' }
];

@Component({
  selector: 'app-auth',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './auth.component.html',
  styleUrls: ['./auth.css']
})
export class AuthComponent implements AfterViewInit, OnDestroy {
  @ViewChild('globeContainer', { static: false }) globeContainer!: ElementRef;
  
  @HostListener('window:resize')
  onWindowResize() {
    if (this.globeInstance && this.globeContainer) {
      const width = this.globeContainer.nativeElement.clientWidth;
      const height = this.globeContainer.nativeElement.clientHeight;
      this.globeInstance.width(width).height(height);
    }
  }
  
  isLogin = true;
  loading = false;
  errorMessage = '';
  isGlitching = false;
  accountType: 'firm' | 'individual' = 'firm';
  
  private globeInstance: any = null;
  private orbitInterval: any = null;
  private toggleLocked = false;

  loginData = { email: '', password: '' };
  signupData = { 
    name: '', 
    email: '', 
    password: '',
    type: 'firm' as 'firm' | 'individual'
  };

  constructor(
    private authService: AuthService, 
    private router: Router,
    @Inject(PLATFORM_ID) private platformId: Object,
    private cdr: ChangeDetectorRef
  ) {}

  async ngAfterViewInit() {
    if (isPlatformBrowser(this.platformId)) {
      // Small timeout to ensure container has dimensions
      setTimeout(async () => {
        if (!this.globeContainer) return;
        
        const Globe = (await import('globe.gl')).default as any;
        
        const width = this.globeContainer.nativeElement.clientWidth || 500;
        const height = this.globeContainer.nativeElement.clientHeight || 500;

        this.globeInstance = Globe()(this.globeContainer.nativeElement)
          .width(width)
          .height(height)
          .backgroundColor('rgba(0,0,0,0)')
          .showGlobe(true)
          .showAtmosphere(true)
          .atmosphereColor('#00f2ff')
          .atmosphereAltitude(0.2)
          .globeImageUrl('//unpkg.com/three-globe/example/img/earth-water.png')
          .bumpImageUrl('//unpkg.com/three-globe/example/img/earth-topology.png')
          .arcsData(ARC_DATA)
          .arcStartLat((d: any) => d.startLat)
          .arcStartLng((d: any) => d.startLng)
          .arcEndLat((d: any) => d.endLat)
          .arcEndLng((d: any) => d.endLng)
          .arcColor((d: any) => [d.startColor, d.endColor])
          .arcStroke(1.5)
          .arcDashLength(0.8)
          .arcDashGap(0.1)
          .arcDashAnimateTime(2000)
          .ringsData(HUB_DATA)
          .ringColor((d: any) => d.color)
          .ringMaxRadius((d: any) => d.size)
          .ringPropagationSpeed(1)
          .ringRepeatPeriod(1000);
          
        // Auto-rotate the globe
        this.globeInstance.controls().autoRotate = true;
        this.globeInstance.controls().autoRotateSpeed = 2.0;
        this.globeInstance.controls().enableZoom = false;

        // --- AE-SENTINEL: Satellite ---
        const scene = this.globeInstance.scene();
        const satGroup = new THREE.Group();
        
        const satGeo = new THREE.BoxGeometry(3, 3, 3);
        const satMat = new THREE.MeshBasicMaterial({ color: 0x00f2ff });
        satGroup.add(new THREE.Mesh(satGeo, satMat));

        const beamGeo = new THREE.ConeGeometry(6, 50, 32);
        const beamMat = new THREE.MeshBasicMaterial({ 
          color: 0x00f2ff, transparent: true, opacity: 0.12, side: THREE.DoubleSide
        });
        const beam = new THREE.Mesh(beamGeo, beamMat);
        beam.position.y = -25;
        beam.rotation.x = Math.PI;
        satGroup.add(beam);

        scene.add(satGroup);

        const ORBIT_RADIUS = 150;
        let angle = 0;
        this.orbitInterval = setInterval(() => {
          angle += 0.01;
          const x = ORBIT_RADIUS * Math.cos(angle);
          const y = ORBIT_RADIUS * Math.sin(angle) * Math.sin(0.6);
          const z = ORBIT_RADIUS * Math.sin(angle) * Math.cos(0.6);
          satGroup.position.set(x, y, z);
          satGroup.lookAt(0, 0, 0);
        }, 30);
        this.cdr.detectChanges();
      }, 150);
    }
  }

  ngOnDestroy() {
    if (this.orbitInterval) {
      clearInterval(this.orbitInterval);
    }
    if (this.globeInstance && this.globeInstance.renderer) {
      this.globeInstance.renderer().dispose();
    }
  }

  toggleMode(event?: Event) {
    if (event) {
      event.preventDefault();
      event.stopPropagation();
    }
    
    if (this.toggleLocked) return;
    
    this.toggleLocked = true;
    this.isGlitching = true;

    setTimeout(() => {
      this.isLogin = !this.isLogin;
      this.errorMessage = '';
      this.cdr.detectChanges();
      setTimeout(() => {
        this.isGlitching = false;
        this.toggleLocked = false;
        this.cdr.detectChanges();
      }, 200);
    }, 150);
  }

  setAccountType(type: 'firm' | 'individual', event: Event) {
    if (event) {
      event.preventDefault();
      event.stopPropagation();
    }
    this.accountType = type;
    this.cdr.detectChanges();
  }

  onLogin() {
    this.loading = true;
    this.errorMessage = '';
    this.authService.login(this.loginData).subscribe({
      next: () => this.router.navigate(['/']),
      error: (err) => {
        this.errorMessage = err.error?.error || 'Authorization failed. Check your data.';
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }

  onSignup() {
    this.loading = true;
    this.errorMessage = '';
    this.signupData.type = this.accountType;
    this.authService.signUp(this.signupData).subscribe({
      next: () => this.router.navigate(['/']),
      error: (err) => {
        this.errorMessage = err.error?.error || 'Registration failed.';
        this.loading = false;
        this.cdr.detectChanges();
      }
    });
  }
}
