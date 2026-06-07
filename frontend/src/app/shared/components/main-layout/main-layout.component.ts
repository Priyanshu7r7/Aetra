import { Component, OnInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { RouterModule, Router, ActivatedRoute } from '@angular/router';
import { AuthService } from '../../../core/services/auth.service';
import { SearchService, SearchResults } from '../../../core/services/search.service';
import { ShortcutService } from '../../../core/services/shortcut.service';
import { Subject, of } from 'rxjs';
import { debounceTime, distinctUntilChanged, switchMap, catchError } from 'rxjs/operators';
import { FormsModule } from '@angular/forms';
import { TradeAcademyHubComponent } from '../trade-academy-hub/trade-academy-hub.component';
import { ThemeService } from '../../../core/services/theme.service';

@Component({
  selector: 'app-main-layout',
  standalone: true,
  imports: [CommonModule, RouterModule, FormsModule, TradeAcademyHubComponent],
  templateUrl: './main-layout.component.html',
  styleUrls: ['./main-layout.component.css']
})
export class MainLayoutComponent implements OnInit {
  userRole = '';
  sidebarOpen = true;
  userName = '';
  userInitial = '';
  showEducationHub = false;

  // Search State
  searchQuery = '';
  searchResults: SearchResults | null = null;
  isSearching = false;
  showSearchResults = false;
  private searchSubject = new Subject<string>();

  constructor(
    private authService: AuthService, 
    private router: Router,
    private route: ActivatedRoute,
    private searchService: SearchService,
    private shortcutService: ShortcutService,
    public themeService: ThemeService
  ) {}

  ngOnInit() {
    // Check screen size for initial state
    if (typeof window !== 'undefined' && window.innerWidth < 1024) {
      this.sidebarOpen = false;
    }

    // Subscribe to query params for Academy Hub state
    this.route.queryParams.subscribe(params => {
      this.showEducationHub = params['academy'] === 'open';
    });

    const user = this.authService.getCurrentUser();
    if (user) {
      this.userName = user.name || 'User';
      this.userRole = (user.role || '').replace('_', ' ').replace(/\b\w/g, (l: string) => l.toUpperCase());
      this.userInitial = this.userName.charAt(0).toUpperCase();
    }

    // Initialize Search Listener
    this.searchSubject.pipe(
      debounceTime(300),
      distinctUntilChanged(),
      switchMap(query => {
        if (!query || query.length < 2) {
          return of({ leads: [], deals: [], documents: [] });
        }
        this.isSearching = true;
        return this.searchService.search(query).pipe(
          catchError(() => of({ leads: [], deals: [], documents: [] }))
        );
      })
    ).subscribe(results => {
      this.searchResults = results;
      this.isSearching = false;
      this.showSearchResults = !!(results.leads.length || results.deals.length || results.documents.length);
    });

    // Listen for Shortcuts
    this.shortcutService.shortcuts$.subscribe(action => {
      if (action === 'FOCUS_SEARCH') {
        if (!this.router.url.includes('/workspace/')) {
          const searchInput = document.getElementById('globalSearchInput');
          if (searchInput) searchInput.focus();
        }
      }
      if (action === 'CLOSE') {
        this.closeSearch();
      }
    });
  }

  onSearchChange(query: string) {
    this.searchSubject.next(query);
  }

  closeSearch() {
    this.showSearchResults = false;
    this.searchQuery = '';
  }

  getModifierKey(): string {
    if (typeof window === 'undefined') return 'Ctrl';
    return navigator.platform.toUpperCase().indexOf('MAC') >= 0 ? '⌘' : 'Ctrl';
  }

  navigateTo(path: any[]) {
    this.router.navigate(path);
    this.closeSearch();
  }


  toggleSidebar() {
    this.sidebarOpen = !this.sidebarOpen;
  }

  logout() {
    this.authService.logout();
    this.router.navigate(['/auth']);
  }

  openAcademy() {
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { academy: 'open' },
      queryParamsHandling: 'merge'
    });
  }

  closeAcademy() {
    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: { academy: null },
      queryParamsHandling: 'merge'
    });
  }
}
