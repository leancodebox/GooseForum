package captchaOpt

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/mojocn/base64Captcha"
)

const (
	captchaExpiration = 3 * time.Minute
	captchaNamespace  = "image-captchas"
)

var imageCaptcha = &captchaStore{
	// Preserve the lifetime of all issued answers in memory until consumption or expiry.
	answers: sharedcache.New[string](captchaNamespace, math.MaxUint64),
}

type captchaStore struct {
	answers interface {
		Set(context.Context, string, string, time.Duration) error
		Get(context.Context, string) (string, bool, error)
		Take(context.Context, string) (string, bool, error)
	}
}

func (s *captchaStore) Set(id, answer string) error {
	return s.answers.Set(context.Background(), id, answer, captchaExpiration)
}

func (s *captchaStore) Get(id string, clear bool) string {
	get := s.answers.Get
	if clear {
		get = s.answers.Take
	}
	answer, found, err := get(context.Background(), id)
	if err != nil || !found {
		if err != nil {
			slog.Error("read image captcha failed", "error", err)
		}
		return ""
	}
	return answer
}

func (s *captchaStore) Verify(id, answer string, clear bool) bool {
	stored := s.Get(id, clear)
	return stored != "" && strings.EqualFold(stored, answer)
}

// GenerateCaptcha 生成验证码
func GenerateCaptcha() (string, string) {
	// 配置验证码参数
	driver := base64Captcha.NewDriverDigit(
		80,  // 高度
		240, // 宽度
		6,   // 验证码长度
		0.7, // 干扰强度
		80,  // 行数
	)

	// 生成验证码
	c := base64Captcha.NewCaptcha(driver, imageCaptcha)
	id, b64s, _, err := c.Generate()
	if err != nil {
		slog.Error("generate captcha failed", "error", err)
		return "", ""
	}

	return id, b64s // 返回验证码ID和base64图片字符串
}

// VerifyCaptcha 验证验证码
func VerifyCaptcha(captchaId, captchaCode string) bool {
	if captchaId == "" || captchaCode == "" {
		return false
	}
	return imageCaptcha.Verify(captchaId, captchaCode, true)
}
