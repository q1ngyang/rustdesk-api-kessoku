package utils

import (
	"crypto/rand"
	"fmt"
	"image/color"
	"math/big"
	"time"

	"github.com/mojocn/base64Captcha"
)

// A single familiar typeface without crossing lines or arithmetic. Only
// rasterisation is delegated to the driver. IDs and codes use crypto/rand.
var webDigits = base64Captcha.NewDriverString(50, 150, 0, 0, 4, "0123456789", &color.RGBA{R: 246, G: 248, B: 255, A: 255}, nil, []string{"wqy-microhei.ttc"})

type B64StringCaptchaProvider struct{}

func (B64StringCaptchaProvider) Generate() (string, string, string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", "", "", err
	}
	code := fmt.Sprintf("%04d", n)
	return rand.Text(), code, code, nil
}
func (B64StringCaptchaProvider) Expiration() time.Duration { return 5 * time.Minute }
func (B64StringCaptchaProvider) Draw(content string) (string, error) {
	item, err := webDigits.DrawCaptcha(content)
	if err != nil {
		return "", err
	}
	return item.EncodeB64string(), nil
}
