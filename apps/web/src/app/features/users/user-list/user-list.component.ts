import { Component, Input, Output, EventEmitter } from '@angular/core';
import { MatIconModule } from '@angular/material/icon';
import { MatButtonModule } from '@angular/material/button';
import { MatMenuModule } from '@angular/material/menu';

import { User } from '../../../core/models/models';

@Component({
  selector: 'app-user-list',
  standalone: true,
  imports: [MatIconModule, MatButtonModule, MatMenuModule],
  template: `
    @if (users.length === 0) {
      <p class="px-4 py-3 text-sm text-white/50 italic">No users yet — click + to add one.</p>
    }

    <nav>
      @for (user of users; track user.id) {
        <div
          [class]="rowClass(user.id)"
          (click)="userSelected.emit(user.id)"
        >
          <!-- Admin gets a star icon; normal users get a person icon -->
          <mat-icon [class]="user.isAdmin ? 'text-yellow-400 flex-none' : 'text-white/50 flex-none'">
            {{ user.isAdmin ? 'star' : 'person' }}
          </mat-icon>
          <div class="flex-1 min-w-0">
            <div class="flex items-center gap-1.5">
              <span class="text-sm font-semibold text-white truncate">{{ user.name }}</span>
              @if (user.isAdmin) {
                <span class="text-[10px] font-bold text-yellow-400 uppercase tracking-wide">Admin</span>
              }
            </div>
            <div class="text-xs text-white/50 truncate">
              @if (user.username) {
                <span class="font-mono">{{ user.username }}</span>
                @if (user.email) { <span class="mx-1">·</span> }
              }
              {{ user.email }}
            </div>
          </div>
          <button
            mat-icon-button
            [matMenuTriggerFor]="menu"
            (click)="$event.stopPropagation()"
            class="opacity-0 group-hover:opacity-100 transition-opacity flex-none !w-8 !h-8"
          >
            <mat-icon class="!text-base text-white/60">more_vert</mat-icon>
          </button>
          <mat-menu #menu="matMenu">
            <button mat-menu-item (click)="editUser.emit(user)">
              <mat-icon>edit</mat-icon> Edit
            </button>
            <button mat-menu-item (click)="deleteUser.emit(user.id)" class="!text-red-600">
              <mat-icon class="!text-red-600">delete</mat-icon> Delete
            </button>
          </mat-menu>
        </div>
      }
    </nav>
  `,
})
export class UserListComponent {
  @Input() users: User[] = [];
  @Input() selectedUserId: number | null = null;

  @Output() userSelected = new EventEmitter<number>();
  @Output() editUser     = new EventEmitter<User>();
  @Output() deleteUser   = new EventEmitter<number>();

  rowClass(id: number): string {
    const base = 'group flex items-center gap-3 px-4 py-3 cursor-pointer ' +
                 'border-b border-white/10 hover:bg-white/10 transition-colors ';
    return id === this.selectedUserId
      ? base + 'bg-white/15 border-l-4 border-l-blue-400'
      : base;
  }
}
