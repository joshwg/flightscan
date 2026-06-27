import { Component, OnInit, inject, signal, computed } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';
import { MatMenuModule } from '@angular/material/menu';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatSnackBar, MatSnackBarModule } from '@angular/material/snack-bar';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';

import { UserService } from '../../core/services/user.service';
import { SearchService } from '../../core/services/search.service';
import { MAX_SEARCHES_PER_USER } from '../../core/constants';
import { User, FlightSearch } from '../../core/models/models';
import { UserListComponent } from '../users/user-list/user-list.component';
import { SearchListComponent } from '../searches/search-list/search-list.component';
import { UserFormDialogComponent } from '../users/user-form-dialog/user-form-dialog.component';
import { SearchFormDialogComponent } from '../searches/search-form-dialog/search-form-dialog.component';

@Component({
  selector: 'app-dashboard',
  standalone: true,
  imports: [
    RouterLink,
    MatMenuModule,
    MatProgressBarModule,
    MatSnackBarModule,
    MatDialogModule,
    UserListComponent,
    SearchListComponent,
  ],
  template: `
    <div class="flex flex-col h-screen bg-gray-100">

      <!-- ── Navbar — matches reference: bg-blue-700, FA plane icon, Actions dropdown ── -->
      <nav class="bg-blue-700 text-white shadow flex-none z-10">
        <div class="max-w-5xl mx-auto px-4 py-3 flex justify-between items-center">
          <a routerLink="/dashboard"
             class="flex items-center gap-2 font-bold text-lg text-white no-underline">
            <i class="fas fa-plane-departure"></i>
            FlightScan
          </a>
          <div class="relative flex items-center gap-2 text-sm">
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

      <!-- ── Body: sidebar + main ── -->
      <div class="flex flex-1 overflow-hidden">

        <!-- Sidebar: user list -->
        <aside class="w-64 bg-white shadow-sm border-r border-gray-200 flex flex-col overflow-y-auto flex-none">
          <div class="flex items-center justify-between px-4 py-3 border-b border-gray-100">
            <span class="text-xs font-bold text-gray-500 uppercase tracking-widest">Users</span>
            @if (auth.isAdmin()) {
              <button (click)="openAddUser()"
                      title="Add user"
                      class="text-gray-500 hover:text-blue-600 transition-colors p-1">
                <i class="fas fa-plus text-sm"></i>
              </button>
            }
          </div>
          <app-user-list
            [users]="users()"
            [selectedUserId]="selectedUserId()"
            (userSelected)="selectUser($event)"
            (editUser)="openEditUser($event)"
            (deleteUser)="handleDeleteUser($event)"
          />
        </aside>

        <!-- Main: search grid -->
        <main class="flex-1 overflow-y-auto flex flex-col">
          <div class="flex-1 max-w-5xl w-full mx-auto px-4 py-8">

            <!-- Content header -->
            <div class="flex items-center justify-between mb-6">
              @if (selectedUser(); as user) {
                <h1 class="text-2xl font-bold text-gray-800 m-0">
                  {{ user.name }}'s Flight Alerts
                </h1>
                <button
                  (click)="openAddSearch()"
                  [disabled]="searches().length >= MAX_SEARCHES"
                  [title]="searches().length >= MAX_SEARCHES ? 'Limit of ' + MAX_SEARCHES + ' searches reached' : ''"
                  class="bg-blue-600 hover:bg-blue-700 text-white font-semibold px-4 py-2 rounded shadow text-sm
                         disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
                >
                  <i class="fas fa-plus mr-1"></i> Add Route
                </button>
              } @else {
                <h1 class="text-2xl font-bold text-gray-500 font-normal m-0">
                  Select a user to manage their tracked flights
                </h1>
              }
            </div>

            <!-- Empty state when no user selected -->
            @if (!selectedUser()) {
              <div class="bg-white rounded-lg shadow p-12 text-center text-gray-400">
                <i class="fas fa-route text-6xl text-blue-200 mb-4"></i>
                <p class="text-lg font-medium text-gray-500 mb-1">No user selected</p>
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

          </div>

          <!-- Footer -->
          <footer class="px-4 py-4 border-t border-gray-200 bg-white flex items-center justify-between text-xs text-gray-400">
            <span>© {{ year }} New Leaf Software, LLC</span>
            <nav class="flex gap-4">
              <a routerLink="/privacy" class="hover:text-blue-600 hover:underline">Privacy Policy</a>
              <a routerLink="/terms"   class="hover:text-blue-600 hover:underline">Terms &amp; Conditions</a>
            </nav>
          </footer>
        </main>

      </div>
    </div>
  `,
})
export class DashboardComponent implements OnInit {
  private userSvc   = inject(UserService);
  private searchSvc = inject(SearchService);
  private snack     = inject(MatSnackBar);
  private dialog    = inject(MatDialog);
  readonly auth     = inject(AuthService);

  readonly year        = new Date().getFullYear();
  readonly MAX_SEARCHES = MAX_SEARCHES_PER_USER;

  users          = signal<User[]>([]);
  selectedUserId = signal<number | null>(null);
  searches       = signal<FlightSearch[]>([]);
  loading        = signal(false);

  selectedUser = computed(() =>
    this.users().find(u => u.id === this.selectedUserId()) ?? null,
  );

  ngOnInit(): void { this.loadUsers(); }

  // ── Users ──────────────────────────────────────────────────────────────────

  loadUsers(): void {
    this.loading.set(true);
    this.userSvc.getUsers().subscribe({
      next: users => {
        this.users.set(users ?? []);
        if (users?.length && !this.selectedUserId()) {
          // Default to the currently logged-in user's own dashboard,
          // not the first user in the list.
          const me = this.auth.currentUser();
          const ownEntry = me ? users.find(u => u.id === me.id) : null;
          this.selectUser(ownEntry ? ownEntry.id : users[0].id);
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
      .afterClosed().subscribe(u => { if (u) { this.loadUsers(); this.snack.open('User updated.', undefined, { duration: 3000 }); } });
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
    this.dialog.open(SearchFormDialogComponent, { width: '600px', maxHeight: '90vh', data: { userId }, autoFocus: 'dialog' })
      .afterClosed().subscribe(s => { if (s) { this.loadSearches(userId); this.snack.open('Route added.', undefined, { duration: 3000 }); } });
  }

  openEditSearch(search: FlightSearch): void {
    this.dialog.open(SearchFormDialogComponent, { width: '600px', maxHeight: '90vh', data: { userId: search.userId, search } })
      .afterClosed().subscribe(s => { if (s) { const uid = this.selectedUserId(); if (uid) this.loadSearches(uid); this.snack.open('Route updated.', undefined, { duration: 3000 }); } });
  }

  handleRunSearch(searchId: number): void {
    this.loading.set(true);
    this.searchSvc.runSearch(searchId).subscribe({
      next: r => { this.loading.set(false); this.snack.open(r.summary, 'Dismiss', { duration: 7000 }); const uid = this.selectedUserId(); if (uid) this.loadSearches(uid); },
      error: () => { this.loading.set(false); this.snack.open('Search run failed.', 'Dismiss', { duration: 4000 }); },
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
