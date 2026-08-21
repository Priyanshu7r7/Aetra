package utils

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// SendEmailWithAttachment sends a simple MIME email via standard net/smtp
func SendEmailWithAttachment(to, cc, subject, message, filename string, attachmentBytes []byte) error {
	smtpHost := os.Getenv("SMTP_HOST")
	smtpPort := os.Getenv("SMTP_PORT")
	smtpUser := os.Getenv("SMTP_USER")
	smtpPass := os.Getenv("SMTP_PASSWORD")
	smtpSender := os.Getenv("SMTP_SENDER")

	if smtpHost == "" || smtpPort == "" {
		return errors.New("SMTP configuration is missing on the server")
	}

	if smtpSender == "" {
		smtpSender = "noreply@revoxim.com"
	}

	recipients := append([]string{to}, parseList(cc)...)
	if len(recipients) == 0 || recipients[0] == "" {
		return errors.New("recipient address is empty")
	}

	boundary := "revoxim-boundary-" + fmt.Sprintf("%x", time.Now().UnixNano())

	var body bytes.Buffer

	// Write Headers
	body.WriteString(fmt.Sprintf("From: %s\r\n", smtpSender))
	body.WriteString(fmt.Sprintf("To: %s\r\n", to))
	if cc != "" {
		body.WriteString(fmt.Sprintf("Cc: %s\r\n", cc))
	}
	body.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	body.WriteString("MIME-Version: 1.0\r\n")
	body.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=%s\r\n", boundary))
	body.WriteString("\r\n")

	// Message part
	body.WriteString(fmt.Sprintf("--%s\r\n", boundary))
	body.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	body.WriteString("\r\n")
	body.WriteString(message + "\r\n")
	body.WriteString("\r\n")

	// Attachment part
	if len(attachmentBytes) > 0 && filename != "" {
		encoded := base64.StdEncoding.EncodeToString(attachmentBytes)
		// wrap base64 at 76 characters limit per line
		encoded = wrapBase64(encoded, 76)

		body.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		body.WriteString(fmt.Sprintf("Content-Type: application/pdf; name=\"%s\"\r\n", filename))
		body.WriteString("Content-Transfer-Encoding: base64\r\n")
		body.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=\"%s\"\r\n", filename))
		body.WriteString("\r\n")
		body.WriteString(encoded + "\r\n")
		body.WriteString("\r\n")
	}

	// Close Boundary
	body.WriteString(fmt.Sprintf("--%s--\r\n", boundary))

	auth := smtp.PlainAuth("", smtpUser, smtpPass, smtpHost)

	// In some environments, SMTP needs no auth
	if smtpUser == "" {
		auth = nil
	}

	err := smtp.SendMail(smtpHost+":"+smtpPort, auth, smtpSender, recipients, body.Bytes())
	if err != nil {
		return fmt.Errorf("failed to dial SMTP relay: %w", err)
	}

	return nil
}

func parseList(lst string) []string {
	if lst == "" {
		return nil
	}
	raw := strings.Split(lst, ",")
	var cleaned []string
	for _, r := range raw {
		r = strings.TrimSpace(r)
		if r != "" {
			cleaned = append(cleaned, r)
		}
	}
	return cleaned
}

func wrapBase64(s string, width int) string {
	var result string
	for i := 0; i < len(s); i += width {
		end := i + width
		if end > len(s) {
			end = len(s)
		}
		result += s[i:end] + "\r\n"
	}
	return result
}
