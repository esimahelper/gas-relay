package main

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

// ==========================================
// ⚙️ تنظیمات اصلی اسکریپت (Config)
// ==========================================
const (
	AuthKey       = "cSASy5O0qZ9y"
	ListenPort    = ":56438"
	UseLocalProxy = true
	LocalProxyURL = "http://127.0.0.1:2081" // مثال: "http://127.0.0.1:1080" یا "http://127.0.0.1:2080"
)

// ساختارهای داده برای ورودی و خروجی JSON
type Payload struct {
	K string            `json:"k,omitempty"` // Auth Key
	U string            `json:"u,omitempty"` // URL
	M string            `json:"m,omitempty"` // Method
	H map[string]string `json:"h,omitempty"` // Headers
	B string            `json:"b,omitempty"` // Base64 Body
	R *bool             `json:"r,omitempty"` // Allow Redirects
	Q []Payload         `json:"q,omitempty"` // Batch Requests
}

type Response struct {
	S int               `json:"s,omitempty"` // Status
	H map[string]string `json:"h,omitempty"` // Headers
	B string            `json:"b,omitempty"` // Base64 Body
	E string            `json:"e,omitempty"` // Error
	Q []Response        `json:"q,omitempty"` // Batch Responses
}

// هدرهایی که نباید از کلاینت به مقصد نهایی کپی شوند
var skipHeaders = map[string]bool{
	"host":              true,
	"connection":        true,
	"content-length":    true,
	"transfer-encoding": true,
	"accept-encoding":   true,
}

// استفاده از Transport سراسری برای مدیریت بهینه استخر کانکشن‌ها (Connection Pooling)
var httpTransport *http.Transport

func init() {
	httpTransport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}

	// تنظیم پروکسی لوکال (Xray/WARP) در صورت فعال بودن
	if UseLocalProxy && LocalProxyURL != "" {
		proxyURL, err := url.Parse(LocalProxyURL)
		if err == nil {
			httpTransport.Proxy = http.ProxyURL(proxyURL)
		}
	}
}

func main() {
	// راه‌اندازی سرور Fiber با تنظیمات بهینه
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
		BodyLimit:             50 * 1024 * 1024, // محدودیت حجم بادی تا ۵۰ مگابایت
	})

	app.Post("/relay", handleRelay)

	fmt.Println("==================================================")
	fmt.Println("🚀 Golang Fiber Relay Node is running!")
	fmt.Println("📍 Port:", ListenPort)
	if UseLocalProxy {
		fmt.Println("🛡️ Local Proxy: ENABLED (" + LocalProxyURL + ")")
	} else {
		fmt.Println("🛡️ Local Proxy: DISABLED (Direct Connection)")
	}
	fmt.Println("==================================================")

	err := app.Listen(ListenPort)
	if err != nil {
		fmt.Printf("Error starting server: %v\n", err)
	}
}

func handleRelay(c *fiber.Ctx) error {
	var req Payload
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"e": "invalid json"})
	}

	// ۱. بررسی کلید امنیتی
	if req.K != AuthKey {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"e": "unauthorized"})
	}

	// ۲. پردازش دسته‌ای (Batch) - در صورت وجود آرایه Q
	if len(req.Q) > 0 {
		results := make([]Response, len(req.Q))
		for i, item := range req.Q {
			results[i] = processSingleRequest(item)
		}
		return c.JSON(Response{Q: results})
	}

	// ۳. پردازش تکی (Single)
	return c.JSON(processSingleRequest(req))
}

func processSingleRequest(req Payload) Response {
	if req.U == "" {
		return Response{E: "bad url"}
	}

	method := "GET"
	if req.M != "" {
		method = strings.ToUpper(req.M)
	}

	// دیکد کردن Body از Base64 (اگر وجود داشت)
	var reqBody io.Reader
	if req.B != "" {
		decodedBody, err := base64.StdEncoding.DecodeString(req.B)
		if err == nil {
			reqBody = bytes.NewReader(decodedBody)
		}
	}

	// ساخت درخواست خام HTTP
	httpReq, err := http.NewRequest(method, req.U, reqBody)
	if err != nil {
		return Response{S: 500, E: "failed to create request: " + err.Error()}
	}

	// تزریق هدرهای مجاز
	for k, v := range req.H {
		if !skipHeaders[strings.ToLower(k)] {
			httpReq.Header.Set(k, v)
		}
	}

	// ساخت کلاینت اختصاصی برای این ریکوئست جهت جلوگیری از تداخل (Race Condition)
	client := &http.Client{
		Transport: httpTransport,
		Timeout:   30 * time.Second,
		// مدیریت رفتار Redirect با جلوگیری از Shadowing متغیرها
		CheckRedirect: func(redirectReq *http.Request, via []*http.Request) error {
			if req.R != nil && !*req.R {
				return http.ErrUseLastResponse // متوقف کردن ریدایرکت
			}
			return nil
		},
	}

	// شلیک درخواست به سمت اینترنت آزاد
	resp, err := client.Do(httpReq)
	if err != nil {
		return Response{S: 502, E: "Hetzner Fetch Failed: " + err.Error()}
	}
	defer resp.Body.Close()

	// خواندن پاسخ سرور مقصد
	respBodyBytes, _ := io.ReadAll(resp.Body)

	// تبدیل پاسخ به Base64 برای ارسال امن در قالب JSON
	encodedBody := base64.StdEncoding.EncodeToString(respBodyBytes)

	// استخراج هدرهای پاسخ
	respHeaders := make(map[string]string)
	for k, v := range resp.Header {
		if len(v) > 0 {
			respHeaders[k] = v[0] // فقط اولین مقدار هر هدر را می‌گیریم
		}
	}

	return Response{
		S: resp.StatusCode,
		H: respHeaders,
		B: encodedBody,
	}
}
