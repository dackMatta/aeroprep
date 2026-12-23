// Package payments wraps M-Pesa STK push (Safaricom Daraja).
// Default is test mode: payments succeed instantly. Set MPESA_MODE=live for real charges.
package payments

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

func Live() bool { return os.Getenv("MPESA_MODE") == "live" }

func base() string {
	if v := os.Getenv("MPESA_BASE"); v != "" {
		return v
	}
	return "https://sandbox.safaricom.co.ke"
}

// NormalizePhone turns 0712345678 / +254712345678 into 254712345678.
func NormalizePhone(p string) (string, error) {
	p = strings.NewReplacer(" ", "", "+", "", "-", "").Replace(p)
	if strings.HasPrefix(p, "0") {
		p = "254" + p[1:]
	}
	if len(p) != 12 || !strings.HasPrefix(p, "254") {
		return "", errors.New("Enter a Kenyan mobile number like 0712 345 678.")
	}
	return p, nil
}

func token() (string, error) {
	req, _ := http.NewRequest("GET", base()+"/oauth/v1/generate?grant_type=client_credentials", nil)
	req.SetBasicAuth(os.Getenv("MPESA_KEY"), os.Getenv("MPESA_SECRET"))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var t struct {
		AccessToken string `json:"access_token"`
	}
	json.NewDecoder(res.Body).Decode(&t)
	if t.AccessToken == "" {
		return "", errors.New("M-Pesa authentication failed.")
	}
	return t.AccessToken, nil
}

// STKPush sends the payment prompt and returns the CheckoutRequestID.
func STKPush(phone string, amount int, ref string) (string, error) {
	if !Live() {
		return "MOCK-" + ref, nil
	}
	tok, err := token()
	if err != nil {
		return "", err
	}
	ts := time.Now().Format("20060102150405")
	sc := os.Getenv("MPESA_SHORTCODE")
	body, _ := json.Marshal(map[string]any{
		"BusinessShortCode": sc,
		"Password":          base64.StdEncoding.EncodeToString([]byte(sc + os.Getenv("MPESA_PASSKEY") + ts)),
		"Timestamp":         ts,
		"TransactionType":   "CustomerPayBillOnline",
		"Amount":            amount,
		"PartyA":            phone,
		"PartyB":            sc,
		"PhoneNumber":       phone,
		"CallBackURL":       os.Getenv("MPESA_CALLBACK_URL"),
		"AccountReference":  ref,
		"TransactionDesc":   "AeroPrep module access",
	})
	req, _ := http.NewRequest("POST", base()+"/mpesa/stkpush/v1/processrequest", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var out struct{ CheckoutRequestID, ResponseCode, ResponseDescription string }
	json.NewDecoder(res.Body).Decode(&out)
	if out.ResponseCode != "0" {
		return "", fmt.Errorf("M-Pesa: %s", out.ResponseDescription)
	}
	return out.CheckoutRequestID, nil
}
