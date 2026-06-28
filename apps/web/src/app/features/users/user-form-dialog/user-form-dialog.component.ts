import { Component, inject, OnInit, signal } from '@angular/core';
import {
  ReactiveFormsModule,
  FormBuilder,
  Validators,
  AbstractControl,
  ValidationErrors,
  AsyncValidatorFn,
} from '@angular/forms';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { HttpClient } from '@angular/common/http';
import { debounceTime, distinctUntilChanged, first, map, switchMap } from 'rxjs/operators';
import { of, timer } from 'rxjs';

import { AuthService } from '../../../core/services/auth.service';
import { UserService } from '../../../core/services/user.service';
import { User } from '../../../core/models/models';
import { MIN_PASSWORD_LENGTH, TIMEZONES } from '../../../core/constants';

export interface UserFormDialogData { user?: User; }

function passwordMatchValidator(group: AbstractControl): ValidationErrors | null {
  const pw  = group.get('password')?.value as string;
  const cpw = group.get('confirmPassword')?.value as string;
  return pw && cpw && pw !== cpw ? { passwordMismatch: true } : null;
}

/** Common input classes matching the old template style */
const INPUT = 'shadow border rounded w-full py-2 px-3 text-sm text-gray-700 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-transparent';
const SELECT_CLS = INPUT + ' bg-white';
const LABEL = 'block text-sm font-bold text-gray-700 mb-1';
const ERROR_MSG = 'text-red-600 text-xs mt-1';
const SECTION = 'space-y-4';

@Component({
  selector: 'app-user-form-dialog',
  standalone: true,
  imports: [ReactiveFormsModule, MatDialogModule],
  template: `
    <!-- Dialog header -->
    <div class="px-6 pt-6 pb-4 border-b border-gray-100">
      <h2 class="text-xl font-bold text-gray-800">
        {{ isEdit ? 'Edit User' : 'Add User' }}
      </h2>
    </div>

    <!-- Dialog body -->
    <div class="px-6 py-5 overflow-y-auto max-h-[65vh]">
      <form [formGroup]="form" class="${SECTION}">

        <!-- Username -->
        <div>
          <label class="${LABEL}" for="dlg-username">Username *</label>
          <input id="dlg-username" type="text" formControlName="username"
                 autocomplete="off" placeholder="jsmith"
                 class="${INPUT}"
                 [class.border-red-400]="invalid('username')">
          @if (form.get('username')?.status === 'PENDING') {
            <p class="text-xs text-gray-400 mt-1 flex items-center gap-1">
              <span class="w-3 h-3 border-2 border-blue-400 border-t-transparent rounded-full animate-spin inline-block"></span>
              Checking availability…
            </p>
          } @else if (err('username', 'required')) {
            <p class="${ERROR_MSG}">Username is required</p>
          } @else if (err('username', 'pattern')) {
            <p class="${ERROR_MSG}">3–30 characters: letters, digits, _ . -</p>
          } @else if (form.get('username')?.hasError('usernameTaken') && form.get('username')?.dirty) {
            <p class="${ERROR_MSG}">Username is already taken</p>
          }
        </div>

        <!-- Display name -->
        <div>
          <label class="${LABEL}" for="dlg-name">Full name *</label>
          <input id="dlg-name" type="text" formControlName="name"
                 autocomplete="off" placeholder="Jane Smith"
                 class="${INPUT}"
                 [class.border-red-400]="invalid('name')">
          @if (err('name', 'required')) {
            <p class="${ERROR_MSG}">Name is required</p>
          }
        </div>

        <!-- Email -->
        <div>
          <label class="${LABEL}" for="dlg-email">Email</label>
          <input id="dlg-email" type="email" formControlName="email"
                 placeholder="jane@example.com"
                 class="${INPUT}">
          <p class="text-xs text-gray-400 mt-1">Required for email alerts</p>
          @if (form.get('email')?.status === 'PENDING') {
            <p class="text-xs text-gray-400 mt-1 flex items-center gap-1">
              <span class="w-3 h-3 border-2 border-blue-400 border-t-transparent rounded-full animate-spin inline-block"></span>
              Checking…
            </p>
          } @else if (err('email', 'email')) {
            <p class="${ERROR_MSG}">Enter a valid email address</p>
          } @else if (form.get('email')?.hasError('emailTaken') && form.get('email')?.dirty) {
            <p class="${ERROR_MSG}">Email address is already in use</p>
          }
        </div>

        <!-- Phone -->
        <div>
          <label class="${LABEL}" for="dlg-phone">Phone (E.164)</label>
          <input id="dlg-phone" type="text" formControlName="phone"
                 placeholder="+13035550199"
                 class="${INPUT}">
          <p class="text-xs text-gray-400 mt-1">Required for SMS alerts — include country code, e.g. +1…</p>
        </div>

        <!-- Timezone -->
        <div>
          <label class="${LABEL}" for="dlg-tz">Timezone</label>
          <select id="dlg-tz" formControlName="timezone" class="${SELECT_CLS}">
            @for (tz of timezones; track tz) {
              <option [value]="tz">{{ tz }}</option>
            }
          </select>
        </div>

        <!-- Notification prefs -->
        <div class="flex gap-6">
          <label class="flex items-center gap-2 text-sm cursor-pointer select-none">
            <input type="checkbox" formControlName="emailEnabled"
                   class="form-checkbox text-blue-600 rounded">
            <span class="text-gray-700">Email alerts</span>
          </label>
          <label class="flex items-center gap-2 text-sm cursor-pointer select-none">
            <input type="checkbox" formControlName="smsEnabled"
                   class="form-checkbox text-blue-600 rounded">
            <span class="text-gray-700">SMS alerts</span>
          </label>
        </div>

        @if (callerIsAdmin) {
          <!-- Admin flag -->
          <hr class="border-gray-100">
          <label class="flex items-center gap-2 text-sm cursor-pointer select-none">
            <input type="checkbox" formControlName="isAdmin"
                   class="form-checkbox text-blue-600 rounded">
            <span class="font-bold text-gray-700">Administrator</span>
          </label>
          <p class="text-xs text-gray-400 -mt-2 ml-6">
            Admins can create users, set passwords, and manage all routes.
          </p>
          <hr class="border-gray-100">
        }

        <!-- Password -->
        <p class="text-sm font-bold text-gray-700">
          {{ isEdit ? 'Change password (leave blank to keep current)' : 'Set password' }}
        </p>

        <div>
          <label class="${LABEL}" for="dlg-pw">
            {{ isEdit ? 'New password' : 'Password' }}{{ isEdit ? '' : ' *' }}
          </label>
          <div class="relative">
            <input id="dlg-pw"
                   [type]="showPw() ? 'text' : 'password'"
                   formControlName="password"
                   autocomplete="new-password"
                   class="${INPUT} pr-10"
                   [class.border-red-400]="invalid('password')">
            <span class="absolute right-3 top-2.5 cursor-pointer text-gray-400 hover:text-gray-600"
                  (click)="showPw.set(!showPw())">
              <i [class]="showPw() ? 'fas fa-eye-slash' : 'fas fa-eye'"></i>
            </span>
          </div>
          <p class="text-xs text-gray-400 mt-1">Minimum {{ minPasswordLength }} characters</p>
          @if (err('password', 'minlength')) {
            <p class="${ERROR_MSG}">At least {{ minPasswordLength }} characters required</p>
          }
          @if (!isEdit && err('password', 'required')) {
            <p class="${ERROR_MSG}">Password is required</p>
          }
        </div>

        <!-- Confirm password — required for new users; disabled until password has a value -->
        <div>
          <label class="${LABEL}" for="dlg-cpw">Confirm password{{ !isEdit ? ' *' : '' }}</label>
          <div class="relative">
            <input id="dlg-cpw"
                   [type]="showCpw() ? 'text' : 'password'"
                   formControlName="confirmPassword"
                   autocomplete="new-password"
                   class="${INPUT} pr-10"
                   [class.border-red-400]="form.hasError('passwordMismatch') && form.get('confirmPassword')?.dirty">
            <span class="absolute right-3 top-2.5 cursor-pointer text-gray-400 hover:text-gray-600"
                  (click)="showCpw.set(!showCpw())">
              <i [class]="showCpw() ? 'fas fa-eye-slash' : 'fas fa-eye'"></i>
            </span>
          </div>
          @if (form.hasError('passwordMismatch') && form.get('confirmPassword')?.dirty) {
            <p class="${ERROR_MSG}">Passwords do not match</p>
          }
          @if (!isEdit && !form.get('password')?.value) {
            <p class="text-xs text-gray-400 mt-1">Enter the password above first</p>
          }
        </div>

      </form>

      <!-- Server error — stays visible without dismissing the dialog -->
      @if (serverError()) {
        <div class="mx-6 mt-3 bg-red-50 border border-red-300 text-red-700 px-4 py-3 rounded text-sm flex items-start gap-2">
          <i class="fas fa-exclamation-circle mt-0.5 flex-none"></i>
          <span>{{ serverError() }}</span>
        </div>
      }
    </div>

    <!-- Dialog footer -->
    <div class="px-6 py-4 border-t border-gray-100 flex justify-end gap-3">
      <button type="button" (click)="cancel()"
              class="bg-gray-100 hover:bg-gray-200 text-gray-700 font-semibold py-2 px-5 rounded text-sm transition-colors">
        Cancel
      </button>
      <button type="button" (click)="submit()"
              [disabled]="form.invalid || form.pending || saving || checking"
              class="bg-blue-600 hover:bg-blue-700 text-white font-semibold py-2 px-5 rounded text-sm
                     disabled:opacity-50 disabled:cursor-not-allowed transition-colors">
        @if (checking) { <span class="w-3 h-3 border-2 border-white border-t-transparent rounded-full animate-spin inline-block mr-1"></span> }
        {{ saving ? 'Saving…' : isEdit ? 'Save Changes' : 'Add User' }}
      </button>
    </div>
  `,
})
export class UserFormDialogComponent implements OnInit {
  private fb        = inject(FormBuilder);
  private userSvc   = inject(UserService);
  private http      = inject(HttpClient);
  private dialogRef = inject(MatDialogRef<UserFormDialogComponent>);
  private data: UserFormDialogData = inject(MAT_DIALOG_DATA) ?? {};
  private auth      = inject(AuthService);

  readonly timezones         = TIMEZONES;
  readonly minPasswordLength = MIN_PASSWORD_LENGTH;
  showPw      = signal(false);
  showCpw     = signal(false);
  serverError = signal('');
  readonly isEdit        = !!this.data.user;
  readonly callerIsAdmin = this.auth.isAdmin();
  saving = false;

  form = this.fb.group(
    {
      username:        ['',
        [Validators.required, Validators.pattern(/^[a-zA-Z0-9_.\-]{3,30}$/)],
        [this.usernameAvailableValidator()],
      ],
      name:            ['', Validators.required],
      email:           ['', Validators.email, [this.emailAvailableValidator()]],
      phone:           [''],
      timezone:        ['America/Chicago', Validators.required],
      emailEnabled:    [true],
      smsEnabled:      [false],
      isAdmin:         [false],
      password:        ['', this.isEdit
        ? [Validators.minLength(MIN_PASSWORD_LENGTH)]
        : [Validators.required, Validators.minLength(MIN_PASSWORD_LENGTH)]],
      confirmPassword: [''],
    },
    { validators: passwordMatchValidator },
  );

  /** True while an async availability check is pending. */
  get checking(): boolean {
    const u = this.form.get('username');
    const e = this.form.get('email');
    return u?.status === 'PENDING' || e?.status === 'PENDING';
  }

  private usernameAvailableValidator(): AsyncValidatorFn {
    return (ctrl: AbstractControl) => {
      const value = (ctrl.value as string ?? '').trim();
      if (!value || ctrl.disabled) return of(null);
      const excludeId = this.data.user?.id ?? 0;
      return timer(400).pipe(
        switchMap(() => this.userSvc.checkUsername(value, excludeId)),
        map(available => (available ? null : { usernameTaken: true })),
        first(),
      );
    };
  }

  private emailAvailableValidator(): AsyncValidatorFn {
    return (ctrl: AbstractControl) => {
      const value = (ctrl.value as string ?? '').trim();
      if (!value) return of(null); // email is optional
      const excludeId = this.data.user?.id ?? 0;
      return timer(400).pipe(
        switchMap(() => this.userSvc.checkEmail(value, excludeId)),
        map(available => (available ? null : { emailTaken: true })),
        first(),
      );
    };
  }

  ngOnInit(): void {
    if (this.data.user) {
      this.form.patchValue(this.data.user);
      this.form.get('username')?.disable(); // username is immutable after creation
    } else {
      // New user — confirm password is required.
      this.form.get('confirmPassword')?.setValidators(Validators.required);
      this.form.get('confirmPassword')?.updateValueAndValidity();
    }
    if (!this.callerIsAdmin) this.form.get('isAdmin')?.disable();

    // Disable confirmPassword until the password field has a value.
    // Use the reactive API (enable/disable) rather than [disabled] in the template
    // to avoid Angular's 'changed after checked' warning on reactive forms.
    const cpw = this.form.get('confirmPassword')!;
    const pw  = this.form.get('password')!;
    const syncCpw = (val: string | null) => val ? cpw.enable() : cpw.disable();
    syncCpw(pw.value ?? '');
    pw.valueChanges.subscribe(syncCpw);
  }

  /** True if the control is invalid and has been touched. */
  invalid(name: string): boolean {
    const c = this.form.get(name);
    return !!(c?.invalid && c.touched);
  }

  err(name: string, errorKey: string): boolean {
    const c = this.form.get(name);
    return !!(c?.hasError(errorKey) && c.touched);
  }

  submit(): void {
    if (this.form.invalid || this.form.pending || this.checking) return;
    this.saving = true;
    this.serverError.set('');
    const v = this.form.getRawValue();

    const payload: Omit<User, 'id' | 'createdAt'> = {
      username:     v.username ?? '',
      name:         v.name!,
      email:        v.email ?? '',
      phone:        v.phone ?? '',
      timezone:     v.timezone!,
      emailEnabled: !!v.emailEnabled,
      smsEnabled:   !!v.smsEnabled,
      isAdmin:      this.callerIsAdmin ? !!v.isAdmin : false,
    };

    const save$ = this.isEdit
      ? this.userSvc.updateUser(this.data.user!.id, payload)
      : this.userSvc.createUser({ ...payload, password: v.password ?? '' } as any);

    save$.subscribe({
      next: (user: User) => {
        if (this.isEdit && v.password) {
          this.userSvc.setPassword(user.id, v.password).subscribe({
            complete: () => this.dialogRef.close(user),
            error: (err) => {
              this.saving = false;
              this.serverError.set(
                err?.error?.error ?? 'Failed to update password. Please try again.');
            },
          });
        } else {
          this.dialogRef.close(user);
        }
      },
      error: (err) => {
        this.saving = false;
        // Don't dismiss the dialog — show the error inline so the user can fix it.
        const msg = err?.error?.error;
        this.serverError.set(
          msg ?? (this.isEdit ? 'Failed to save changes.' : 'Failed to create user.')
        );
      },
    });
  }

  cancel(): void { this.dialogRef.close(null); }
}
