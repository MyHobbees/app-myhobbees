package mail

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
)

var ErrDisabled = errors.New("mail disabled")

type Message struct {
	From    string
	ReplyTo string
	To      string
	Subject string
	HTML    string
	Text    string
}

type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

type Service struct {
	mailer  Mailer
	from    string
	replyTo string
	enabled bool
}

func NewService(mailer Mailer, from, replyTo string, enabled bool) *Service {
	return &Service{mailer: mailer, from: from, replyTo: replyTo, enabled: enabled && mailer != nil && from != ""}
}

func (s *Service) Enabled() bool { return s != nil && s.enabled }

func (s *Service) send(ctx context.Context, to string, c content) error {
	if !s.Enabled() {
		return ErrDisabled
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return errors.New("mail: empty recipient")
	}
	html, text, err := render(c)
	if err != nil {
		return err
	}
	return s.mailer.Send(ctx, Message{From: s.from, ReplyTo: s.replyTo, To: to, Subject: c.Subject, HTML: html, Text: text})
}

// --- Default service, built once from the environment ---

var (
	defaultMu      sync.Mutex
	defaultService *Service
)

func Default(ctx context.Context) *Service {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultService != nil {
		return defaultService
	}
	enabled := strings.EqualFold(strings.TrimSpace(os.Getenv("MAIL_ENABLED")), "true")
	from := strings.TrimSpace(os.Getenv("MAIL_FROM"))
	replyTo := strings.TrimSpace(os.Getenv("MAIL_REPLY_TO"))
	if !enabled || from == "" {
		if enabled {
			log.Printf("mail: MAIL_ENABLED=true but MAIL_FROM is empty, emails stay disabled")
		}
		defaultService = NewService(nil, from, replyTo, false)
		return defaultService
	}
	mailer, err := NewSESMailer(ctx)
	if err != nil {
		log.Printf("mail: ses client: %v", err)
		defaultService = NewService(nil, from, replyTo, false)
		return defaultService
	}
	defaultService = NewService(mailer, from, replyTo, true)
	return defaultService
}

func SetDefault(s *Service) func() {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	previous := defaultService
	defaultService = s
	return func() {
		defaultMu.Lock()
		defer defaultMu.Unlock()
		defaultService = previous
	}
}
