import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';

@Component({
  selector: 'app-privacy',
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
          <h1 class="text-2xl font-bold text-gray-800 mb-1">Privacy Policy</h1>
          <p class="text-xs text-gray-400 mb-6">Effective date: May 1, 2026</p>

          <p class="text-sm text-gray-600 mb-4">
            This Privacy Policy describes how <strong>New Leaf Software, LLC</strong>
            ("we," "us," or "our") collects, uses, and protects information you provide
            when using FlightScan.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">1. Information We Collect</h2>
          <ul class="list-disc list-inside text-sm text-gray-600 space-y-1">
            <li>Account credentials (username, hashed password)</li>
            <li>Contact details you voluntarily provide (email address, phone number)</li>
            <li>Flight search preferences (routes, departure windows, preferred airlines)</li>
            <li>Usage data (login timestamps, scan history)</li>
          </ul>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">2. How We Use Your Information</h2>
          <ul class="list-disc list-inside text-sm text-gray-600 space-y-1">
            <li>To deliver daily flight price alerts via email and/or SMS</li>
            <li>To authenticate your account and maintain session security</li>
            <li>To send account-related notices (password resets, invitations)</li>
            <li>To improve the reliability and features of FlightScan</li>
          </ul>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">3. Third-Party Services</h2>
          <p class="text-sm text-gray-600 mb-2">
            We use the following third-party services to operate FlightScan:
          </p>
          <ul class="list-disc list-inside text-sm text-gray-600 space-y-1">
            <li>
              <strong>Third-party flight data provider</strong> — to retrieve live
              flight pricing data on your behalf
            </li>
            <li>
              <strong>ClickSend</strong> — to deliver SMS and email notifications
            </li>
          </ul>
          <p class="text-sm text-gray-600 mt-2">
            Your contact information (email/phone) may be passed to ClickSend solely for the
            purpose of delivering notifications you have requested. We do not sell or share
            your data with any other third parties.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">4. Data Retention</h2>
          <p class="text-sm text-gray-600">
            Your account data is retained for as long as your account is active. Flight price
            history is retained to support trend data within the application. You may request
            deletion of your account by contacting us at the address below.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">5. Security</h2>
          <p class="text-sm text-gray-600">
            Passwords are stored as secure hashes and are never stored or transmitted in plain
            text. All data in transit is protected using HTTPS/TLS.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">6. Your Rights</h2>
          <p class="text-sm text-gray-600">
            You may update or remove your contact information at any time via your Account
            profile page. To request full account deletion, contact us at
            <a href="mailto:josh&#64;new-leaf.com" class="text-blue-600 hover:underline">
              josh&#64;new-leaf.com</a>.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">7. Changes to This Policy</h2>
          <p class="text-sm text-gray-600">
            We may update this Privacy Policy from time to time. Continued use of FlightScan
            after changes are posted constitutes acceptance of the revised policy.
          </p>

          <h2 class="text-base font-semibold text-gray-700 mt-6 mb-2">8. Contact</h2>
          <p class="text-sm text-gray-600">
            New Leaf Software, LLC<br>
            <a href="mailto:josh&#64;new-leaf.com" class="text-blue-600 hover:underline">
              josh&#64;new-leaf.com</a>
          </p>
        </article>

        <p class="text-center text-xs text-gray-400 mt-6">
          <a routerLink="/terms" class="hover:underline">Terms &amp; Conditions</a>
          &nbsp;·&nbsp;
          © {{ year }} New Leaf Software, LLC
        </p>

      </div>
    </div>
  `,
})
export class PrivacyComponent {
  readonly year = new Date().getFullYear();
}
