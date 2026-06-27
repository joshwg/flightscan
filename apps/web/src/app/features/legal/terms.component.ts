import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';

@Component({
  selector: 'app-terms',
  standalone: true,
  imports: [RouterLink],
  template: `
    <div class="min-h-screen bg-gray-100 py-10 px-4">
      <div class="max-w-3xl mx-auto">

        <div class="mb-6">
          <a routerLink="/" class="text-blue-600 hover:underline text-sm">
            ← Back to FlightScan
          </a>
        </div>

        <article class="bg-white rounded-xl shadow-sm px-8 py-8">
          <h1 class="text-2xl font-bold text-gray-800 mb-1">Terms &amp; Conditions</h1>
          <p class="text-xs text-gray-400 mb-6">Effective date: May 1, 2026</p>

          <p class="text-sm text-gray-600 mb-4">
            Please read these Terms &amp; Conditions ("Terms") carefully before using
            FlightScan, operated by <strong>New Leaf Software, LLC</strong>
            ("Company," "we," "us"). By accessing or using FlightScan you agree to be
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
            for SMS. You may disable notifications at any time from your Account profile page.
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
            expressly disclaims all warranties, whether express, implied, or statutory, including
            but not limited to implied warranties of merchantability and fitness for a particular
            purpose.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">7. Limitation of Liability</h2>
          <p class="text-sm text-gray-600">
            To the fullest extent permitted by law, New Leaf Software, LLC shall not be liable for
            any indirect, incidental, special, or consequential damages arising from your use of
            or inability to use FlightScan.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">8. Changes to Terms</h2>
          <p class="text-sm text-gray-600">
            We reserve the right to modify these Terms at any time. Continued use of the service
            following notice of changes constitutes acceptance of the revised Terms.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">9. Governing Law</h2>
          <p class="text-sm text-gray-600">
            These Terms are governed by the laws of the State of Colorado, without regard to its
            conflict-of-law provisions.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">10. Contact</h2>
          <p class="text-sm text-gray-600">
            New Leaf Software, LLC<br>
            <a href="mailto:josh&#64;new-leaf.com" class="text-blue-600 hover:underline">
              josh&#64;new-leaf.com</a>
          </p>
        </article>

        <p class="text-center text-xs text-gray-400 mt-6">
          <a routerLink="/privacy" class="hover:underline">Privacy Policy</a>
          &nbsp;·&nbsp;
          © {{ year }} New Leaf Software, LLC
        </p>

      </div>
    </div>
  `,
})
export class TermsComponent {
  readonly year = new Date().getFullYear();
}
