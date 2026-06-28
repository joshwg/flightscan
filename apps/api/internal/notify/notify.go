package notify

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"log"
	"strings"
	"time"

	resend "github.com/resend/resend-go/v2"

	"flightscan/apps/api/internal/model"
)

// ─── Sender interface ─────────────────────────────────────────────────────────

type Sender interface {
	SendPriceDrop(ctx context.Context, user model.User, searchItem model.FlightSearch, summary string) error
	Channel() string
}

// ─── Multiplexer ──────────────────────────────────────────────────────────────

type Multiplexer struct {
	senders []Sender
}

func NewMultiplexer(senders ...Sender) *Multiplexer {
	return &Multiplexer{senders: senders}
}

func (m *Multiplexer) NotifyPriceDrop(ctx context.Context, user model.User, searchItem model.FlightSearch, summary string) []error {
	var errs []error
	for _, sender := range m.senders {
		if err := sender.SendPriceDrop(ctx, user, searchItem, summary); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", sender.Channel(), err))
		}
	}
	return errs
}

// ─── Resend email sender ──────────────────────────────────────────────────────

// ResendSender delivers price-drop alerts via the Resend API.
// Set RESEND_API_KEY and RESEND_FROM_ADDRESS in the environment.
//
// For testing without a verified domain, use:
//   RESEND_FROM_ADDRESS=onboarding@resend.dev
// Note: onboarding@resend.dev can only deliver to your Resend-verified email.
// To send to real users, verify a domain or individual addresses at resend.com.
type ResendSender struct {
	client      *resend.Client
	fromAddress string // e.g. "FlightScan <alerts@yourdomain.com>"
}

func NewResendSender(apiKey, fromAddress string) *ResendSender {
	return &ResendSender{
		client:      resend.NewClient(apiKey),
		fromAddress: fromAddress,
	}
}

func (r *ResendSender) Channel() string { return "email" }

func (r *ResendSender) SendPriceDrop(ctx context.Context, user model.User, fs model.FlightSearch, summary string) error {
	if user.Email == "" {
		log.Printf("resend: skipping user %d — no email address", user.ID)
		return nil
	}
	if !user.EmailEnabled {
		return nil
	}

	subject, htmlBody, textBody := buildEmailContent(fs, summary, user.Name)

	params := &resend.SendEmailRequest{
		From:    r.fromAddress,
		To:      []string{user.Email},
		Subject: subject,
		Html:    htmlBody,
		Text:    textBody,
	}

	sent, err := r.client.Emails.SendWithContext(ctx, params)
	if err != nil {
		return fmt.Errorf("resend send: %w", err)
	}
	log.Printf("resend: sent price-drop email to %s (id=%s)", user.Email, sent.Id)
	return nil
}

// ─── Email content builder ────────────────────────────────────────────────────

// emailData holds the values injected into the email templates.
type emailData struct {
	RecipientName string
	Route         string   // "ORD → LAX"
	CabinClass    string   // "Economy"
	TripType      string   // "Round Trip" | "One Way"
	CurrentPrice  string   // "$523"
	PreviousPrice string   // "$612" (may be empty)
	Savings       string   // "$89" (may be empty)
	DepartDate    string
	ReturnDate    string // empty for one-way
	FlexNote      string // "±1 day flexibility" (empty when flex=0)
	BookURL       string
	Year          int
}

func buildEmailContent(fs model.FlightSearch, summary, recipientName string) (subject, htmlBody, textBody string) {
	// Parse summary: "Economy ORD → LAX now $523.40 | was $612.00 | https://..."
	parts := strings.SplitN(summary, " | ", 3)
	priceInfo := parts[0] // "Economy ORD → LAX now $523.40"
	wasInfo := ""
	bookURL := ""
	if len(parts) > 1 { wasInfo = strings.TrimSpace(parts[1]) } // "was $612.00"
	if len(parts) > 2 { bookURL = strings.TrimSpace(parts[2]) }

	// Extract current price from "… now $523.40"
	currentPrice := ""
	if idx := strings.LastIndex(priceInfo, " now "); idx >= 0 {
		currentPrice = priceInfo[idx+5:]
	}

	// Extract previous price from "was $612.00"
	previousPrice := ""
	if strings.HasPrefix(wasInfo, "was ") {
		previousPrice = wasInfo[4:]
	}

	// Compute savings if both prices are present.
	savings := ""
	if currentPrice != "" && previousPrice != "" {
		var cur, prev float64
		fmt.Sscanf(strings.TrimPrefix(currentPrice, "$"), "%f", &cur)
		fmt.Sscanf(strings.TrimPrefix(previousPrice, "$"), "%f", &prev)
		if prev > cur {
			savings = fmt.Sprintf("$%.0f", prev-cur)
		}
	}

	// Route details
	route := fmt.Sprintf("%s → %s", fs.OriginAirport, fs.DestinationAirport)
	cabin := strings.ToUpper(fs.CabinClass[:1]) + fs.CabinClass[1:]
	tripType := "One Way"
	if fs.TripType == "round_trip" {
		tripType = "Round Trip"
	}

	departDate := fs.DepartureDate.Format("Jan 2, 2006")
	returnDate := ""
	if fs.ReturnDate != nil {
		returnDate = fs.ReturnDate.Format("Jan 2, 2006")
	}

	flexNote := ""
	if fs.DepartureFlexDays > 0 {
		flexNote = fmt.Sprintf("±%d day", fs.DepartureFlexDays)
		if fs.DepartureFlexDays > 1 {
			flexNote += "s"
		}
		flexNote += " flexibility"
	}

	data := emailData{
		RecipientName: recipientName,
		Route:         route,
		CabinClass:    cabin,
		TripType:      tripType,
		CurrentPrice:  currentPrice,
		PreviousPrice: previousPrice,
		Savings:       savings,
		DepartDate:    departDate,
		ReturnDate:    returnDate,
		FlexNote:      flexNote,
		BookURL:       bookURL,
		Year:          time.Now().Year(),
	}

	subject = fmt.Sprintf("✈ Price drop: %s now %s", route, currentPrice)
	if savings != "" {
		subject += fmt.Sprintf(" (save %s)", savings)
	}

	var htmlBuf, textBuf bytes.Buffer
	_ = emailHTMLTmpl.Execute(&htmlBuf, data)
	_ = emailTextTmpl.Execute(&textBuf, data)
	return subject, htmlBuf.String(), textBuf.String()
}

// ─── Email templates ──────────────────────────────────────────────────────────

var emailHTMLTmpl = template.Must(template.New("email-html").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>FlightScan Price Alert</title>
</head>
<body style="margin:0;padding:0;background:#f3f4f6;font-family:Arial,Helvetica,sans-serif;">
<table width="100%" cellpadding="0" cellspacing="0" style="background:#f3f4f6;padding:24px 0;">
  <tr><td align="center">
    <table width="600" cellpadding="0" cellspacing="0" style="max-width:600px;width:100%;background:#ffffff;border-radius:12px;overflow:hidden;box-shadow:0 2px 8px rgba(0,0,0,.08);">

      <!-- Header -->
      <tr><td style="background:#1d4ed8;padding:24px 32px;">
        <p style="margin:0;color:#93c5fd;font-size:12px;text-transform:uppercase;letter-spacing:1px;">Flight price alert</p>
        <h1 style="margin:6px 0 0;color:#ffffff;font-size:24px;">✈ Price Drop Found</h1>
      </td></tr>

      <!-- Greeting -->
      <tr><td style="padding:28px 32px 0;">
        <p style="margin:0;color:#374151;font-size:16px;">Hi {{.RecipientName}},</p>
        <p style="margin:10px 0 0;color:#6b7280;font-size:15px;">
          A cheaper fare just appeared for one of your tracked routes.
        </p>
      </td></tr>

      <!-- Price highlight -->
      <tr><td style="padding:24px 32px;">
        <table width="100%" cellpadding="0" cellspacing="0" style="background:#eff6ff;border-radius:8px;border:1px solid #bfdbfe;">
          <tr><td style="padding:20px 24px;">
            <p style="margin:0;color:#1e40af;font-size:13px;font-weight:600;text-transform:uppercase;letter-spacing:0.5px;">{{.Route}}</p>
            <p style="margin:6px 0 0;color:#111827;font-size:36px;font-weight:800;line-height:1;">{{.CurrentPrice}}</p>
            {{if .PreviousPrice}}
            <p style="margin:8px 0 0;color:#6b7280;font-size:14px;">
              Previous best: <span style="text-decoration:line-through;">{{.PreviousPrice}}</span>
              {{if .Savings}}&nbsp;·&nbsp;<strong style="color:#16a34a;">Save {{.Savings}}</strong>{{end}}
            </p>
            {{end}}
          </td></tr>
        </table>
      </td></tr>

      <!-- Flight details -->
      <tr><td style="padding:0 32px 24px;">
        <table width="100%" cellpadding="0" cellspacing="0" style="border-top:1px solid #e5e7eb;padding-top:20px;">
          <tr>
            <td style="padding:6px 0;color:#6b7280;font-size:13px;width:40%;">Cabin</td>
            <td style="padding:6px 0;color:#111827;font-size:13px;font-weight:600;">{{.CabinClass}}</td>
          </tr>
          <tr>
            <td style="padding:6px 0;color:#6b7280;font-size:13px;">Trip type</td>
            <td style="padding:6px 0;color:#111827;font-size:13px;font-weight:600;">{{.TripType}}</td>
          </tr>
          <tr>
            <td style="padding:6px 0;color:#6b7280;font-size:13px;">Departs</td>
            <td style="padding:6px 0;color:#111827;font-size:13px;font-weight:600;">{{.DepartDate}}{{if .FlexNote}} <span style="color:#6b7280;font-weight:400;">({{.FlexNote}})</span>{{end}}</td>
          </tr>
          {{if .ReturnDate}}
          <tr>
            <td style="padding:6px 0;color:#6b7280;font-size:13px;">Returns</td>
            <td style="padding:6px 0;color:#111827;font-size:13px;font-weight:600;">{{.ReturnDate}}</td>
          </tr>
          {{end}}
        </table>
      </td></tr>

      <!-- CTA -->
      {{if .BookURL}}
      <tr><td style="padding:0 32px 32px;text-align:center;">
        <a href="{{.BookURL}}"
           style="display:inline-block;background:#1d4ed8;color:#ffffff;text-decoration:none;font-size:15px;font-weight:700;padding:14px 32px;border-radius:8px;">
          Book Now →
        </a>
      </td></tr>
      {{end}}

      <!-- Footer -->
      <tr><td style="background:#f9fafb;padding:20px 32px;border-top:1px solid #e5e7eb;">
        <p style="margin:0;color:#9ca3af;font-size:12px;line-height:1.6;">
          You're receiving this alert because you track this route in FlightScan.<br>
          To stop alerts for this route, update your notification preferences in the app.<br>
          © {{.Year}} New Leaf Software, LLC
        </p>
      </td></tr>

    </table>
  </td></tr>
</table>
</body>
</html>`))

var emailTextTmpl = template.Must(template.New("email-text").Parse(`✈ Flight Price Drop: {{.Route}}

Hi {{.RecipientName}},

A cheaper fare appeared for one of your tracked routes.

CURRENT PRICE: {{.CurrentPrice}}
{{if .PreviousPrice}}Previous best: {{.PreviousPrice}}{{if .Savings}} — you save {{.Savings}}{{end}}
{{end}}
Route:     {{.Route}}
Cabin:     {{.CabinClass}}
Trip:      {{.TripType}}
Departs:   {{.DepartDate}}{{if .FlexNote}} ({{.FlexNote}}){{end}}
{{if .ReturnDate}}Returns:   {{.ReturnDate}}
{{end}}
{{if .BookURL}}Book now: {{.BookURL}}
{{end}}
---
You're receiving this because you track this route in FlightScan.
Update your preferences in the app to stop alerts.
© {{.Year}} New Leaf Software, LLC
`))

// ─── No-op email sender (used when RESEND_API_KEY is not set) ────────────────

type noOpEmailSender struct{}

func NewNoOpEmailSender() *noOpEmailSender { return &noOpEmailSender{} }

func (n *noOpEmailSender) Channel() string { return "email" }

func (n *noOpEmailSender) SendPriceDrop(_ context.Context, user model.User, _ model.FlightSearch, summary string) error {
	log.Printf("email disabled (no RESEND_API_KEY): would have sent to %s — %s", user.Email, summary)
	return nil
}

// ─── SMS sender (placeholder) ─────────────────────────────────────────────────

type SMSSender struct {
	sender string
}

func NewSMSSender(sender string) *SMSSender {
	return &SMSSender{sender: sender}
}

func (s *SMSSender) Channel() string { return "sms" }

func (s *SMSSender) SendPriceDrop(_ context.Context, user model.User, searchItem model.FlightSearch, summary string) error {
	log.Printf("sms placeholder sender=%s to=%s search=%d summary=%s",
		s.sender, user.Phone, searchItem.ID, summary)
	return nil
}
