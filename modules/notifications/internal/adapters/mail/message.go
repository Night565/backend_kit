package mail

import (
	"bytes"
	"fmt"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"
	"time"

	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
)

func Build(message ports.Message) ([]byte, error) {
	if !message.From.Valid() {
		return nil, fmt.Errorf("mail: from address is invalid")
	}
	if !message.To.Valid() {
		return nil, fmt.Errorf("mail: to address is invalid")
	}
	if message.ReplyTo != nil && !message.ReplyTo.Valid() {
		return nil, fmt.Errorf("mail: reply-to address is invalid")
	}
	if message.Subject == "" || strings.ContainsAny(message.Subject, "\r\n") {
		return nil, fmt.Errorf("mail: subject is invalid")
	}
	if strings.ContainsAny(message.MessageID, "\r\n") {
		return nil, fmt.Errorf("mail: message id is invalid")
	}
	if message.Date.IsZero() {
		return nil, fmt.Errorf("mail: date is required")
	}

	var body bytes.Buffer
	fmt.Fprintf(&body, "From: %s\r\n", message.From.String())
	fmt.Fprintf(&body, "To: %s\r\n", message.To.String())
	if message.ReplyTo != nil {
		fmt.Fprintf(&body, "Reply-To: %s\r\n", message.ReplyTo.String())
	}
	fmt.Fprintf(&body, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", message.Subject))
	fmt.Fprintf(&body, "Date: %s\r\n", message.Date.Format(time.RFC1123Z))
	if message.MessageID != "" {
		fmt.Fprintf(&body, "Message-ID: %s\r\n", message.MessageID)
	}
	body.WriteString("MIME-Version: 1.0\r\n")

	if message.HTML == "" {
		body.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
		body.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
		body.WriteString("\r\n")
		if err := writeQuotedPrintable(&body, message.Text); err != nil {
			return nil, err
		}
		return body.Bytes(), nil
	}

	writer := multipart.NewWriter(&body)
	fmt.Fprintf(&body, "Content-Type: multipart/alternative; boundary=%q\r\n", writer.Boundary())
	body.WriteString("\r\n")

	textPart, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return nil, fmt.Errorf("mail: create text part: %w", err)
	}
	if err := writeQuotedPrintable(textPart, message.Text); err != nil {
		return nil, err
	}

	htmlPart, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/html; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return nil, fmt.Errorf("mail: create html part: %w", err)
	}
	if err := writeQuotedPrintable(htmlPart, message.HTML); err != nil {
		return nil, err
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("mail: close multipart: %w", err)
	}
	return body.Bytes(), nil
}
