import { Component, OnInit, inject, signal, computed } from '@angular/core';
import { RouterLink } from '@angular/router';
import { NgTemplateOutlet } from '@angular/common';
import { BreakpointObserver } from '@angular/cdk/layout';
import { AuthService } from '../../core/services/auth.service';
import { MatMenuModule } from '@angular/material/menu';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatSnackBar, MatSnackBarModule } from '@angular/material/snack-bar';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';

import { UserService } from '../../core/services/user.service';
import { SearchService } from '../../core/services/search.service';
import { ErrorLogService } from '../../core/services/error-log.service';
import { MAX_SEARCHES_PER_USER } from '../../core/constants';
import { AdminStatus, User, FlightSearch } from '../../core/models/models';
import { UserListComponent } from '../users/user-list/user-list.component';
import { SearchListComponent } from '../searches/search-list/search-list.component';
import { UserFormDialogComponent } from '../users/user-form-dialog/user-form-dialog.component';
import { SearchFormDialogComponent } from '../searches/search-form-dialog/search-form-dialog.component';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [
    RouterLink,
    NgTemplateOutlet,
    MatMenuModule,
    MatProgressBarModule,
    MatSnackBarModule,
    MatDialogModule,
    UserListComponent,
    SearchListComponent,
  ],
  template: `
    <!-- Background image with dim overlay -->
    <div class="flex flex-col h-screen relative"
         style="background: url('/runway.jpg') center/cover no-repeat fixed;">

      <!-- Dim overlay — sits between the photo and all content -->
      <div class="absolute inset-0 bg-black/65 z-0 pointer-events-none"></div>

      <!-- All content above the overlay -->
      <div class="relative z-10 flex flex-col h-full">

      <!-- ── Navbar ── -->
      <nav class="bg-blue-700 text-white shadow flex-none z-10">
        <div class="max-w-5xl mx-auto px-4 py-3 flex justify-between items-center">
          <a routerLink="/dashboard"
             class="flex items-center gap-2 font-bold text-lg text-white no-underline">
            <i class="fas fa-plane-departure"></i>
            FlightScan
          </a>
          <div class="flex items-center gap-2 text-sm">
            <span class="opacity-80 mr-1 hidden sm:inline">{{ auth.currentUser()?.name }}</span>
            <button [matMenuTriggerFor]="navMenu"
                    class="flex items-center gap-1 bg-blue-600 hover:bg-blue-800 px-3 py-1 rounded
                           text-white text-sm font-medium focus:outline-none">
              Actions <i class="fas fa-chevron-down text-xs ml-1"></i>
            </button>
            <mat-menu #navMenu="matMenu">
              @if (auth.isAdmin()) {
                <button mat-menu-item (click)="openAddUser()">
                  <i class="fas fa-user-plus w-4 text-center text-blue-500 mr-2"></i> Add user
                </button>
              }
              <!-- My Account — available to all users -->
              <button mat-menu-item (click)="openMyAccount()">
                <i class="fas fa-user-circle w-4 text-center text-blue-500 mr-2"></i> My Account
              </button>
              <a mat-menu-item routerLink="/privacy">
                <i class="fas fa-shield-alt w-4 text-center text-gray-400 mr-2"></i> Privacy Policy
              </a>
              <a mat-menu-item routerLink="/terms">
                <i class="fas fa-file-contract w-4 text-center text-gray-400 mr-2"></i> Terms &amp; Conditions
              </a>
              <button mat-menu-item (click)="auth.logout()" class="!text-red-600">
                <i class="fas fa-sign-out-alt w-4 text-center mr-2"></i> Sign out
              </button>
            </mat-menu>
          </div>
        </div>
      </nav>

      @if (loading()) {
        <mat-progress-bar mode="indeterminate" class="flex-none" />
      }

      <!-- ════════════════════════════════════════════════════════════════════
           ADMIN VIEW — sidebar with user list + selectable user content
           ════════════════════════════════════════════════════════════════ -->
      @if (auth.isAdmin()) {

        <!-- ── Mobile admin layout ── -->
        @if (isMobile()) {
          <div class="flex-1 overflow-y-auto">
            <div class="max-w-5xl mx-auto px-4 py-6">
              @if (users().length > 1) {
                <div class="mb-4">
                  <label class="block text-xs font-bold text-gray-500 uppercase tracking-widest mb-1">
                    Viewing user
                  </label>
                  <select class="shadow border rounded w-full py-2 px-3 text-sm text-gray-700
                                 focus:outline-none focus:ring-2 focus:ring-blue-500 bg-white"
                          (change)="selectUser(+$any($event.target).value)">
                    @for (u of users(); track u.id) {
                      <option [value]="u.id" [selected]="u.id === selectedUserId()">
                        {{ u.name }}{{ u.email ? ' — ' + u.email : '' }}
                      </option>
                    }
                  </select>
                </div>
              }
              <ng-container *ngTemplateOutlet="searchContent; context: {compact: true}" />
            </div>
            <ng-container *ngTemplateOutlet="footer" />
          </div>
        }

        <!-- ── Admin status card ── -->
        @if (adminStatus()) {
          <div class="mx-0 px-4 py-3">
            <div class="bg-white/10 backdrop-blur-md border border-white/15 rounded-lg
                        flex flex-wrap items-center gap-x-6 gap-y-2 px-5 py-3 text-sm text-white/80">

              <!-- Provider -->
              <div class="flex items-center gap-2">
                <i class="fas fa-satellite-dish text-blue-300 w-4 text-center"></i>
                <span class="text-white/50 text-xs uppercase tracking-wide">Provider</span>
                <span class="font-semibold capitalize">{{ adminStatus()!.provider }}</span>
              </div>

              <!-- Last scan -->
              <div class="flex items-center gap-2">
                <i class="fas fa-history text-green-300 w-4 text-center"></i>
                <span class="text-white/50 text-xs uppercase tracking-wide">Last scan</span>
                @if (adminStatus()!.lastSweep) {
                  <span class="font-semibold">{{ fmtDateTime(adminStatus()!.lastSweep!.ranAt) }}</span>
                  <span class="text-white/40 text-xs">
                    — {{ adminStatus()!.lastSweep!.totalSearches }} routes,
                    {{ adminStatus()!.lastSweep!.improved }} drops,
                    {{ adminStatus()!.lastSweep!.errors }} errors
                  </span>
                } @else {
                  <span class="text-white/40 italic">Never run</span>
                }
              </div>

              <!-- Next scan -->
              <div class="flex items-center gap-2">
                <i class="fas fa-clock text-yellow-300 w-4 text-center"></i>
                <span class="text-white/50 text-xs uppercase tracking-wide">Next scan</span>
                <span class="font-semibold">{{ fmtDateTime(adminStatus()!.nextSweepAt) }} UTC</span>
              </div>

              <!-- Scan Now button -->
              <button (click)="triggerScan()"
                      [disabled]="scanning()"
                      class="ml-auto flex items-center gap-1.5 bg-blue-600 hover:bg-blue-700
                             text-white font-semibold text-xs px-3 py-1.5 rounded
                             disabled:opacity-50 transition-colors">
                @if (scanning()) {
                  <span class="w-3 h-3 border-2 border-white border-t-transparent rounded-full animate-spin"></span>
                  Scanning…
                } @else {
                  <i class="fas fa-sync-alt"></i> Scan Now
                }
              </button>
            </div>
          </div>
        }

        <!-- ── Desktop admin layout ── -->
        @if (!isMobile()) {
          <div class="flex flex-1 overflow-hidden">
            <aside class="w-64 bg-white/10 backdrop-blur-md border-r border-white/15 flex flex-col overflow-y-auto flex-none">
              <div class="flex items-center justify-between px-4 py-3 border-b border-white/15">
                <span class="text-xs font-bold text-white/60 uppercase tracking-widest">Users</span>
                <button (click)="openAddUser()" title="Add user"
                        class="text-gray-500 hover:text-blue-600 transition-colors p-1">
                  <i class="fas fa-plus text-sm"></i>
                </button>
              </div>
              <app-user-list
                [users]="users()"
                [selectedUserId]="selectedUserId()"
                (userSelected)="selectUser($event)"
                (editUser)="openEditUser($event)"
                (deleteUser)="handleDeleteUser($event)"
              />
            </aside>
            <main class="flex-1 overflow-y-auto flex flex-col">
              <div class="flex-1 max-w-5xl w-full mx-auto px-4 py-8">
                <ng-container *ngTemplateOutlet="searchContent; context: {compact: false}" />
              </div>
              <ng-container *ngTemplateOutlet="footer" />
            </main>
          </div>
        }

      }

      <!-- ════════════════════════════════════════════════════════════════════
           NORMAL USER VIEW — no sidebar, own searches only
           ════════════════════════════════════════════════════════════════ -->
      @if (!auth.isAdmin()) {
        <div class="flex-1 overflow-y-auto flex flex-col">
          <div class="flex-1 max-w-5xl w-full mx-auto px-4 py-8">
            <ng-container *ngTemplateOutlet="searchContent; context: {compact: false}" />
          </div>
          <ng-container *ngTemplateOutlet="footer" />
        </div>
      }

    </div>

    <!-- ── Shared search content template ── -->
    <ng-template #searchContent let-compact="compact">
      <div class="flex items-center justify-between mb-6">
        @if (selectedUser(); as user) {
          <h1 [class]="compact ? 'text-xl font-bold text-white m-0 drop-shadow' : 'text-2xl font-bold text-white m-0 drop-shadow'">
            {{ auth.isAdmin() ? user.name + "'s" : 'My' }} Flight Alerts
          </h1>
          <button
            (click)="openAddSearch()"
            [disabled]="searches().length >= MAX_SEARCHES"
            [title]="searches().length >= MAX_SEARCHES ? 'Limit of ' + MAX_SEARCHES + ' searches reached' : ''"
            class="bg-blue-600 hover:bg-blue-700 text-white font-semibold rounded shadow text-sm
                   disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
            [class]="compact ? 'px-3 py-2' : 'px-4 py-2'"
          >
            <i class="fas fa-plus mr-1"></i>{{ compact ? 'Add' : 'Add Route' }}
          </button>
        } @else {
          <h1 class="text-2xl font-normal text-white/50 m-0 drop-shadow">
            Select a user to manage their tracked flights
          </h1>
        }
      </div>

      @if (!selectedUser() && auth.isAdmin()) {
        <div class="bg-white/10 backdrop-blur-md rounded-lg border border-white/20
                    p-12 text-center text-white/70">
          <i class="fas fa-route text-6xl text-white/30 mb-4 block"></i>
          <p class="text-lg font-medium text-white/80 mb-1">No user selected</p>
          <p class="text-sm">Add users from the left panel, then track their flights here.</p>
        </div>
      }

      @if (selectedUser()) {
        <app-search-list
          [searches]="searches()"
          [loading]="loading()"
          (runSearch)="handleRunSearch($event)"
          (editSearch)="openEditSearch($event)"
          (deleteSearch)="handleDeleteSearch($event)"
        />
      }
    </ng-template>

    <!-- ── Shared footer template ── -->
    <ng-template #footer>
      <footer class="px-4 py-4 border-t border-white/10 bg-black/30 backdrop-blur-sm
                     flex items-center justify-between text-xs text-white/60">
        <span>© {{ year }} New Leaf Software, LLC</span>
        <nav class="flex gap-4">
          <a routerLink="/privacy" class="hover:text-white hover:underline">Privacy Policy</a>
          <a routerLink="/terms"   class="hover:text-white hover:underline">Terms &amp; Conditions</a>
        </nav>
      </footer>
    </ng-template>

    </div><!-- /background shell -->
  `,
})
export class DashboardComponent implements OnInit {
  private userSvc   = inject(UserService);
  private searchSvc = inject(SearchService);
  private snack     = inject(MatSnackBar);
  private dialog    = inject(MatDialog);
  private bp        = inject(BreakpointObserver);
  private actLog    = inject(ErrorLogService);
  readonly auth     = inject(AuthService);

  readonly year        = new Date().getFullYear();
  readonly MAX_SEARCHES = MAX_SEARCHES_PER_USER;

  isMobile    = signal(false);
  adminStatus = signal<AdminStatus | null>(null);
  scanning    = signal(false);

  users          = signal<User[]>([]);
  selectedUserId = signal<number | null>(null);
  searches       = signal<FlightSearch[]>([]);
  loading        = signal(false);

  selectedUser = computed(() =>
    this.users().find(u => u.id === this.selectedUserId()) ?? null,
  );

  ngOnInit(): void {
    this.bp.observe('(pointer: coarse)').subscribe(r => this.isMobile.set(r.matches));

    if (this.auth.isAdmin()) {
      this.loadAdminStatus();
      // Admins load all users and can switch between them.
      this.loadUsers();
    } else {
      // Normal users only see their own data — no user list API call needed.
      const me = this.auth.currentUser();
      if (me) {
        this.users.set([me]);
        this.selectUser(me.id);
      }
    }
  }

  // ── Admin status ──────────────────────────────────────────────────────────

  loadAdminStatus(): void {
    this.searchSvc.getAdminStatus().subscribe({
      next: s => this.adminStatus.set(s),
      error: () => {},   // non-fatal
    });
  }

  triggerScan(): void {
    this.scanning.set(true);
    this.searchSvc.triggerScan().subscribe({
      next: () => {
        this.actLog.addScan('Batch sweep started — checking all active routes');
        this.snack.open('Scan started — results will appear shortly.', undefined, { duration: 4000 });
        setTimeout(() => { this.loadAdminStatus(); this.scanning.set(false); }, 3000);
      },
      error: (err) => {
        const msg = err?.error?.error ?? 'Failed to start scan.';
        this.actLog.addAppError('BatchScan', msg);
        this.snack.open(msg, 'Dismiss', { duration: 6000 });
        this.scanning.set(false);
      },
    });
  }

  fmtDateTime(iso: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    return isNaN(d.getTime()) ? iso
      : d.toLocaleString('en-US', {
          month: 'short', day: 'numeric',
          hour: 'numeric', minute: '2-digit',
          hour12: true,
        });
  }

  // ── Users (admin only) ────────────────────────────────────────────────────

  loadUsers(): void {
    this.loading.set(true);
    this.userSvc.getUsers().subscribe({
      next: users => {
        this.users.set(users ?? []);
        if (users?.length && !this.selectedUserId()) {
          const me = this.auth.currentUser();
          const own = me ? users.find(u => u.id === me.id) : null;
          this.selectUser(own ? own.id : users[0].id);
        }
        this.loading.set(false);
      },
      error: () => {
        this.snack.open('Cannot reach the API. Is the backend running on :5050?', 'Dismiss', { duration: 6000 });
        this.loading.set(false);
      },
    });
  }

  selectUser(userId: number): void {
    this.selectedUserId.set(userId);
    this.loadSearches(userId);
  }

  openAddUser(): void {
    this.dialog.open(UserFormDialogComponent, { width: '480px', autoFocus: 'dialog' })
      .afterClosed().subscribe(u => { if (u) { this.loadUsers(); this.snack.open('User added.', undefined, { duration: 3000 }); } });
  }

  openEditUser(user: User): void {
    this.dialog.open(UserFormDialogComponent, { width: '480px', data: { user } })
      .afterClosed().subscribe(u => {
        if (u) {
          if (this.auth.isAdmin()) this.loadUsers();
          this.snack.open('User updated.', undefined, { duration: 3000 });
        }
      });
  }

  /** Opens the current user's own profile regardless of admin status. */
  openMyAccount(): void {
    const me = this.auth.currentUser();
    if (!me) return;
    this.dialog.open(UserFormDialogComponent, { width: '480px', data: { user: me } })
      .afterClosed().subscribe(updated => {
        if (updated) {
          // Refresh the auth signal with the updated profile.
          this.auth.loadCurrentUser().subscribe();
          if (!this.auth.isAdmin()) {
            // For normal users, also update the local users list.
            this.users.set([updated]);
          } else {
            this.loadUsers();
          }
          this.snack.open('Account updated.', undefined, { duration: 3000 });
        }
      });
  }

  handleDeleteUser(userId: number): void {
    if (!confirm('Delete this user and all their tracked searches?')) return;
    this.userSvc.deleteUser(userId).subscribe({
      next: () => {
        if (this.selectedUserId() === userId) { this.selectedUserId.set(null); this.searches.set([]); }
        this.loadUsers();
        this.snack.open('User deleted.', undefined, { duration: 3000 });
      },
      error: () => this.snack.open('Delete failed.', 'Dismiss', { duration: 4000 }),
    });
  }

  // ── Searches ───────────────────────────────────────────────────────────────

  loadSearches(userId: number): void {
    this.searchSvc.getUserSearches(userId).subscribe({
      next: s => this.searches.set(s ?? []),
      error: () => this.searches.set([]),
    });
  }

  openAddSearch(): void {
    const userId = this.selectedUserId();
    if (!userId) return;
    this.dialog.open(SearchFormDialogComponent, {
      width: '600px', maxHeight: '90vh', data: { userId }, autoFocus: 'dialog',
    }).afterClosed().subscribe(result => {
      if (result && result.id) {
        this.loadSearches(userId);
        this.snack.open('Route added — fetching initial price…', undefined, { duration: 4000 });
        // Auto-run to get the first price immediately, regardless of admin status.
        // For normal users this is the only way to trigger a run.
        this.handleRunSearch(result.id);
      } else if (result && result.error) {
        this.snack.open(result.error, 'Dismiss', { duration: 6000 });
      }
    });
  }

  openEditSearch(search: FlightSearch): void {
    this.dialog.open(SearchFormDialogComponent, {
      width: '600px', maxHeight: '90vh', data: { userId: search.userId, search },
    }).afterClosed().subscribe(s => {
      if (s) { const uid = this.selectedUserId(); if (uid) this.loadSearches(uid); this.snack.open('Route updated.', undefined, { duration: 3000 }); }
    });
  }

  handleRunSearch(searchId: number): void {
    this.loading.set(true);
    this.searchSvc.runSearch(searchId).subscribe({
      next: r => {
        this.loading.set(false);
        const noOffers = !r.currentSnapshot?.provider; // zero-value snapshot → no offers
        const search = this.searches().find(s => s.id === searchId);
        const route = search
          ? `${search.originAirport}→${search.destinationAirport}`
          : `search ${searchId}`;
        this.actLog.addRun(route, r.summary, noOffers);
        const msg = noOffers ? `⚠️ ${r.summary}` : r.summary;
        this.snack.open(msg, 'Dismiss', { duration: noOffers ? 10000 : 7000 });
        const uid = this.selectedUserId();
        if (uid) this.loadSearches(uid);
      },
      error: (err) => {
        this.loading.set(false);
        const msg = err?.error?.error ?? err?.message ?? 'Search run failed — check the API is reachable.';
        this.actLog.addAppError('RunSearch', msg);
        this.snack.open(msg, 'Dismiss', { duration: 6000 });
      },
    });
  }

  handleDeleteSearch(searchId: number): void {
    if (!confirm('Remove this tracked route?')) return;
    this.searchSvc.deleteSearch(searchId).subscribe({
      next: () => { const uid = this.selectedUserId(); if (uid) this.loadSearches(uid); this.snack.open('Route removed.', undefined, { duration: 3000 }); },
      error: () => this.snack.open('Delete failed.', 'Dismiss', { duration: 4000 }),
    });
  }
}
