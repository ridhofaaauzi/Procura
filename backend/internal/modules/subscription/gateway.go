package subscription

import (
	"bytes"
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const ProviderMidtrans = "midtrans"

var (
	ErrInvalidSignature   = errors.New("signature webhook tidak valid")
	ErrUnknownProvider    = errors.New("provider pembayaran tidak dikenali")
	ErrAmountMismatch     = errors.New("nominal pembayaran tidak sesuai dengan tagihan")
	ErrCurrencyMismatch   = errors.New("mata uang pembayaran tidak sesuai (wajib IDR)")
	ErrGatewayUnavailable = errors.New("layanan payment gateway sedang tidak tersedia")
)

type WebhookOutcome string

const (
	OutcomePaid     WebhookOutcome = "paid"
	OutcomePending  WebhookOutcome = "pending"
	OutcomeFailed   WebhookOutcome = "failed"
	OutcomeRefunded WebhookOutcome = "refunded"
)

type CheckoutRequest struct {
	InvoiceNumber string
	AmountIDR     int64
	PlanCode      string
	PlanName      string
	OrgID         string
	CustomerEmail string
	CustomerName  string
	FinishURL     string
}

type CheckoutSession struct {
	Provider          string
	ProviderInvoiceID string
	PaymentURL        string
	Token             string
}

type WebhookEvent struct {
	Provider          string
	EventID           string
	EventType         string
	ProviderInvoiceID string
	GrossAmountIDR    int64
	Outcome           WebhookOutcome
	RawPayload        []byte
}

// PaymentGateway adalah kontrak adaptor payment gateway (Midtrans, Xendit, dsb.).
type PaymentGateway interface {
	Name() string
	CreateCheckout(ctx context.Context, req CheckoutRequest) (*CheckoutSession, error)
	ParseWebhook(body []byte) (*WebhookEvent, error)
	CheckTransactionStatus(ctx context.Context, providerInvoiceID string) (*WebhookEvent, error)
}

// MidtransGateway mengimplementasikan PaymentGateway menggunakan Midtrans Snap API,
// Core Status API (rekonsiliasi), dan verifikasi signature SHA-512 (OQ-05).
type MidtransGateway struct {
	ServerKey     string
	IsProduction  bool
	BaseURL       string // opsional: override Snap endpoint pada tes
	StatusBaseURL string // opsional: override Core API status endpoint pada tes
	HTTPClient    *http.Client
}

func NewMidtransGateway(serverKey string, isProduction bool) *MidtransGateway {
	return &MidtransGateway{
		ServerKey:    serverKey,
		IsProduction: isProduction,
		HTTPClient:   &http.Client{Timeout: 15 * time.Second},
	}
}

func (g *MidtransGateway) Name() string { return ProviderMidtrans }

func (g *MidtransGateway) baseURL() string {
	if g.BaseURL != "" {
		return strings.TrimRight(g.BaseURL, "/")
	}
	if g.IsProduction {
		return "https://app.midtrans.com"
	}
	return "https://app.sandbox.midtrans.com"
}

func (g *MidtransGateway) statusBaseURL() string {
	if g.StatusBaseURL != "" {
		return strings.TrimRight(g.StatusBaseURL, "/")
	}
	if g.IsProduction {
		return "https://api.midtrans.com"
	}
	return "https://api.sandbox.midtrans.com"
}

func (g *MidtransGateway) httpClient() *http.Client {
	if g.HTTPClient != nil {
		return g.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (g *MidtransGateway) CreateCheckout(ctx context.Context, req CheckoutRequest) (*CheckoutSession, error) {
	if g.ServerKey == "" || req.InvoiceNumber == "" || req.AmountIDR <= 0 {
		return nil, ErrInvalidInput
	}
	payload := map[string]any{
		"transaction_details": map[string]any{
			"order_id":     req.InvoiceNumber,
			"gross_amount": req.AmountIDR,
		},
		"item_details": []map[string]any{
			{
				"id":       req.PlanCode,
				"price":    req.AmountIDR,
				"quantity": 1,
				"name":     fmt.Sprintf("Procura %s (Bulanan)", req.PlanName),
			},
		},
		"customer_details": map[string]any{
			"first_name": req.CustomerName,
			"email":      req.CustomerEmail,
		},
	}
	if req.FinishURL != "" {
		payload["callbacks"] = map[string]string{"finish": req.FinishURL}
	}

	rawReq, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL()+"/snap/v1/transactions", bytes.NewReader(rawReq))
	if err != nil {
		return nil, err
	}
	authVal := base64.StdEncoding.EncodeToString([]byte(g.ServerKey + ":"))
	httpReq.Header.Set("Authorization", "Basic "+authVal)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := g.httpClient().Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGatewayUnavailable, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGatewayUnavailable, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: midtrans status %d", ErrGatewayUnavailable, resp.StatusCode)
	}

	var parsed struct {
		Token       string `json:"token"`
		RedirectURL string `json:"redirect_url"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil || parsed.RedirectURL == "" {
		return nil, fmt.Errorf("%w: respons midtrans tidak valid", ErrGatewayUnavailable)
	}
	return &CheckoutSession{
		Provider:          ProviderMidtrans,
		ProviderInvoiceID: req.InvoiceNumber,
		PaymentURL:        parsed.RedirectURL,
		Token:             parsed.Token,
	}, nil
}

// MidtransSignature menghitung signature SHA-512 Midtrans: sha512(order_id + status_code + gross_amount + server_key).
func MidtransSignature(orderID, statusCode, grossAmount, serverKey string) string {
	sum := sha512.Sum512([]byte(orderID + statusCode + grossAmount + serverKey))
	return hex.EncodeToString(sum[:])
}

func (g *MidtransGateway) ParseWebhook(body []byte) (*WebhookEvent, error) {
	if g.ServerKey == "" {
		return nil, ErrInvalidSignature
	}
	var p struct {
		OrderID           string `json:"order_id"`
		StatusCode        string `json:"status_code"`
		GrossAmount       string `json:"gross_amount"`
		Currency          string `json:"currency"`
		SignatureKey      string `json:"signature_key"`
		TransactionID     string `json:"transaction_id"`
		TransactionStatus string `json:"transaction_status"`
		FraudStatus       string `json:"fraud_status"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, ErrInvalidInput
	}
	if p.OrderID == "" || p.StatusCode == "" || p.GrossAmount == "" || p.SignatureKey == "" || p.TransactionStatus == "" {
		return nil, ErrInvalidSignature
	}

	expected := MidtransSignature(p.OrderID, p.StatusCode, p.GrossAmount, g.ServerKey)
	got := strings.ToLower(strings.TrimSpace(p.SignatureKey))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(got)) != 1 {
		return nil, ErrInvalidSignature
	}

	if p.Currency != "" && !strings.EqualFold(strings.TrimSpace(p.Currency), "IDR") {
		return nil, ErrCurrencyMismatch
	}

	amountIDR, err := parseIDRString(p.GrossAmount)
	if err != nil {
		return nil, ErrInvalidInput
	}

	var outcome WebhookOutcome
	switch strings.ToLower(p.TransactionStatus) {
	case "settlement":
		outcome = OutcomePaid
	case "capture":
		switch strings.ToLower(p.FraudStatus) {
		case "", "accept":
			outcome = OutcomePaid
		case "challenge":
			outcome = OutcomePending
		default:
			outcome = OutcomeFailed
		}
	case "pending":
		outcome = OutcomePending
	case "deny", "cancel", "expire", "failure":
		outcome = OutcomeFailed
	case "refund", "partial_refund", "chargeback", "partial_chargeback":
		outcome = OutcomeRefunded
	default:
		return nil, ErrInvalidInput
	}

	eventID := fmt.Sprintf("%s:%s:%s", p.OrderID, strings.ToLower(p.TransactionStatus), p.StatusCode)
	if p.TransactionID != "" {
		eventID = fmt.Sprintf("%s:%s:%s", p.TransactionID, strings.ToLower(p.TransactionStatus), strings.ToLower(p.FraudStatus))
	}

	return &WebhookEvent{
		Provider:          ProviderMidtrans,
		EventID:           eventID,
		EventType:         strings.ToLower(p.TransactionStatus),
		ProviderInvoiceID: p.OrderID,
		GrossAmountIDR:    amountIDR,
		Outcome:           outcome,
		RawPayload:        sanitizeWebhookPayload(body),
	}, nil
}

// CheckTransactionStatus memeriksa status transaksi langsung ke Midtrans Core API
// (`GET /v2/{order_id}/status`) untuk rekonsiliasi manual jika webhook hilang/terlambat.
func (g *MidtransGateway) CheckTransactionStatus(ctx context.Context, providerInvoiceID string) (*WebhookEvent, error) {
	if g.ServerKey == "" || strings.TrimSpace(providerInvoiceID) == "" {
		return nil, ErrInvalidInput
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		g.statusBaseURL()+"/v2/"+providerInvoiceID+"/status", nil)
	if err != nil {
		return nil, err
	}
	authVal := base64.StdEncoding.EncodeToString([]byte(g.ServerKey + ":"))
	httpReq.Header.Set("Authorization", "Basic "+authVal)
	httpReq.Header.Set("Accept", "application/json")

	resp, err := g.httpClient().Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGatewayUnavailable, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGatewayUnavailable, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: midtrans status api %d", ErrGatewayUnavailable, resp.StatusCode)
	}

	var p struct {
		OrderID           string `json:"order_id"`
		StatusCode        string `json:"status_code"`
		GrossAmount       string `json:"gross_amount"`
		Currency          string `json:"currency"`
		TransactionID     string `json:"transaction_id"`
		TransactionStatus string `json:"transaction_status"`
		FraudStatus       string `json:"fraud_status"`
	}
	if err := json.Unmarshal(respBody, &p); err != nil || p.OrderID == "" || p.TransactionStatus == "" {
		return nil, fmt.Errorf("%w: respons status midtrans tidak valid", ErrGatewayUnavailable)
	}
	if p.Currency != "" && !strings.EqualFold(strings.TrimSpace(p.Currency), "IDR") {
		return nil, ErrCurrencyMismatch
	}
	amountIDR, err := parseIDRString(p.GrossAmount)
	if err != nil {
		return nil, ErrInvalidInput
	}
	outcome, err := mapMidtransOutcome(p.TransactionStatus, p.FraudStatus)
	if err != nil {
		return nil, err
	}
	eventID := fmt.Sprintf("reconcile:%s:%s:%s", p.OrderID, strings.ToLower(p.TransactionStatus), p.StatusCode)
	if p.TransactionID != "" {
		eventID = fmt.Sprintf("reconcile:%s:%s:%s", p.TransactionID, strings.ToLower(p.TransactionStatus), strings.ToLower(p.FraudStatus))
	}
	return &WebhookEvent{
		Provider:          ProviderMidtrans,
		EventID:           eventID,
		EventType:         strings.ToLower(p.TransactionStatus),
		ProviderInvoiceID: p.OrderID,
		GrossAmountIDR:    amountIDR,
		Outcome:           outcome,
		RawPayload:        sanitizeWebhookPayload(respBody),
	}, nil
}

func mapMidtransOutcome(txStatus, fraudStatus string) (WebhookOutcome, error) {
	switch strings.ToLower(txStatus) {
	case "settlement":
		return OutcomePaid, nil
	case "capture":
		switch strings.ToLower(fraudStatus) {
		case "", "accept":
			return OutcomePaid, nil
		case "challenge":
			return OutcomePending, nil
		default:
			return OutcomeFailed, nil
		}
	case "pending":
		return OutcomePending, nil
	case "deny", "cancel", "expire", "failure":
		return OutcomeFailed, nil
	case "refund", "partial_refund", "chargeback", "partial_chargeback":
		return OutcomeRefunded, nil
	default:
		return "", ErrInvalidInput
	}
}

// sanitizeWebhookPayload menghapus signature_key sebelum payload disimpan di billing_webhook_events.
func sanitizeWebhookPayload(raw []byte) []byte {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	delete(m, "signature_key")
	clean, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return clean
}

// parseIDRString mengurai nominal string Midtrans (mis. "1490000.00" atau "1490000") menjadi int64 IDR.
func parseIDRString(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, ErrInvalidInput
	}
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if hasDot {
		for _, ch := range fracPart {
			if ch != '0' {
				return 0, ErrInvalidInput
			}
		}
	}
	v, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil || v < 0 {
		return 0, ErrInvalidInput
	}
	return v, nil
}
