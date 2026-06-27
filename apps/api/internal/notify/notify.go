package notify

import (
	"context"
	"fmt"
	"log"

	"flightscan/apps/api/internal/model"
)

type Sender interface {
	SendPriceDrop(ctx context.Context, user model.User, searchItem model.FlightSearch, summary string) error
	Channel() string
}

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

type EmailSender struct {
	fromAddress string
}

func NewEmailSender(fromAddress string) *EmailSender {
	return &EmailSender{fromAddress: fromAddress}
}

func (s *EmailSender) SendPriceDrop(_ context.Context, user model.User, searchItem model.FlightSearch, summary string) error {
	log.Printf("email placeholder from=%s to=%s search=%d summary=%s", s.fromAddress, user.Email, searchItem.ID, summary)
	return nil
}

func (s *EmailSender) Channel() string {
	return "email"
}

type SMSSender struct {
	sender string
}

func NewSMSSender(sender string) *SMSSender {
	return &SMSSender{sender: sender}
}

func (s *SMSSender) SendPriceDrop(_ context.Context, user model.User, searchItem model.FlightSearch, summary string) error {
	log.Printf("sms placeholder sender=%s to=%s search=%d summary=%s", s.sender, user.Phone, searchItem.ID, summary)
	return nil
}

func (s *SMSSender) Channel() string {
	return "sms"
}
