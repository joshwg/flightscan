import { Component, inject, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { AuthService } from '../../core/services/auth.service';

@Component({
  selector: 'app-agree-terms',
  standalone: true,
  imports: [RouterLink],
  template: `
    <div class="min-h-screen bg-gray-100 py-10 px-4">
      <div class="max-w-3xl mx-auto">

        <!-- Agreement required banner -->
        <div class="bg-yellow-50 border border-yellow-400 text-yellow-800 px-4 py-3 rounded mb-6 text-sm flex items-start gap-2">
          <i class="fas fa-file-contract mt-0.5 flex-none"></i>
          <span>
            <strong>Agreement required.</strong>
            Please read and accept the Terms &amp; Conditions below to continue using FlightScan.
          </span>
        </div>

        <article class="bg-white rounded-xl shadow-sm px-8 py-8">
          <h1 class="text-2xl font-bold text-gray-800 mb-1">Terms &amp; Conditions</h1>
          <p class="text-xs text-gray-400 mb-6">Effective date: May 1, 2026</p>

          <p class="text-sm text-gray-600 mb-4">
            Please read these Terms &amp; Conditions ("Terms") carefully before using
            FlightScan, operated by <strong>New Leaf Software, LLC</strong>
            ("Company," "we," "us"). By clicking <strong>I Agree</strong> you agree to be
            bound by these Terms.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">1. Use of Service</h2>
          <p class="text-sm text-gray-600">
            FlightScan is a private flight price monitoring tool. Access is by invitation only.
            You may not share your account credentials or allow others to access your account.
            You are responsible for all activity that occurs under your account.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">2. Accuracy of Information</h2>
          <p class="text-sm text-gray-600">
            Flight prices displayed are retrieved from third-party sources and may not reflect
            actual availability or final booking prices. New Leaf Software, LLC makes no warranty
            as to the accuracy, completeness, or timeliness of any pricing data.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">3. SMS &amp; Email Notifications</h2>
          <p class="text-sm text-gray-600">
            By enabling SMS or email notifications, you consent to receive automated messages
            from New Leaf Software, LLC via ClickSend. Standard message and data rates may apply
            for SMS. You may disable notifications at any time from your account profile.
            Message frequency varies based on your tracked searches and price activity.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">4. Prohibited Conduct</h2>
          <ul class="list-disc list-inside text-sm text-gray-600 space-y-1">
            <li>Attempting to circumvent authentication or access controls</li>
            <li>Scraping, reverse-engineering, or automated access beyond normal use</li>
            <li>Using the service for any unlawful purpose</li>
            <li>Interfering with the operation of the service or its underlying infrastructure</li>
          </ul>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">5. Intellectual Property</h2>
          <p class="text-sm text-gray-600">
            All software, designs, and content comprising FlightScan are the property of New Leaf
            Software, LLC. No license is granted to copy, modify, or distribute any part of the
            service without prior written consent.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">6. Disclaimer of Warranties</h2>
          <p class="text-sm text-gray-600">
            The service is provided "as is" without warranty of any kind. New Leaf Software, LLC
            expressly disclaims all warranties, whether express, implied, or statutory.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">7. Limitation of Liability</h2>
          <p class="text-sm text-gray-600">
            To the fullest extent permitted by law, New Leaf Software, LLC shall not be liable for
            any indirect, incidental, special, or consequential damages arising from your use of
            or inability to use FlightScan.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">8. Governing Law</h2>
          <p class="text-sm text-gray-600">
            These Terms are governed by the laws of the State of Colorado, without regard to its
            conflict-of-law provisions.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">9. Contact</h2>
          <p class="text-sm text-gray-600">
            New Leaf Software, LLC<br>
            <a href="mailto:josh&#64;new-leaf.com" class="text-blue-600 hover:underline">
              josh&#64;new-leaf.com</a>
          </p>

          <!-- Agreement action -->
          <hr class="border-gray-200 my-6">

          <p class="text-sm text-gray-600 mb-4">
            By clicking <strong>I Agree</strong> you confirm that you have read and accept
            these Terms &amp; Conditions and our
            <a routerLink="/privacy" target="_blank" class="text-blue-600 hover:underline">
              Privacy Policy</a>.
          </p>

          @if (error()) {
            <div class="bg-red-50 border border-red-300 text-red-700 px-4 py-3 rounded text-sm mb-4">
              {{ error() }}
            </div>
          }

          <div class="flex gap-3">
            <button
              (click)="agree()"
              [disabled]="saving()"
              class="bg-blue-600 hover:bg-blue-700 text-white font-semibold px-6 py-2 rounded
                     disabled:opacity-50 disabled:cursor-not-allowed transition-colors flex items-center gap-2"
            >
              @if (saving()) {
                <span class="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin"></span>
                Saving…
              } @else {
                <i class="fas fa-check"></i>
                I Agree — Continue to FlightScan
              }
            </button>

            <button
              (click)="cancel()"
              [disabled]="saving()"
              class="bg-gray-100 hover:bg-gray-200 text-gray-700 font-semibold px-5 py-2 rounded
                     disabled:opacity-50 transition-colors"
            >
              Cancel
            </button>
          </div>

        </article>

      </div>
    </div>
  `,
})
export class AgreeTermsComponent {
  private auth   = inject(AuthService);
  private router = inject(Router);

  saving = signal(false);
  error  = signal('');

  agree(): void {
    this.saving.set(true);
    this.error.set('');
    this.auth.agreeTerms().subscribe({
      next: () => this.router.navigate(['/dashboard']),
      error: () => {
        this.error.set('Could not record your agreement. Please try again.');
        this.saving.set(false);
      },
    });
  }

  cancel(): void {
    this.auth.logout(); // clears session and redirects to /login
  }
}
