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
      <p class="px-4 py-3 text-sm text-gray-400 italic">No users yet — click + to add one.</p>
    }

    <nav>
      @for (user of users; track user.id) {
        <div
          class="group flex items-center gap-3 px-4 py-3 cursor-pointer border-b border-gray-50
                 hover:bg-blue-50 transition-colors"
          [class.bg-blue-50]="user.id === selectedUserId"
          [class.border-l-4]="user.id === selectedUserId"
          [class.border-l-blue-600]="user.id === selectedUserId"
          (click)="userSelected.emit(user.id)"
        >
          <mat-icon class="text-gray-400 flex-none">person</mat-icon>
          <div class="flex-1 min-w-0">
            <div class="text-sm font-semibold text-gray-800 truncate">{{ user.name }}</div>
            <div class="text-xs text-gray-400 truncate">{{ user.email }}</div>
          </div>
          <button
            mat-icon-button
            [matMenuTriggerFor]="menu"
            (click)="$event.stopPropagation()"
            class="opacity-0 group-hover:opacity-100 transition-opacity flex-none !w-8 !h-8"
          >
            <mat-icon class="!text-base">more_vert</mat-icon>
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
}
