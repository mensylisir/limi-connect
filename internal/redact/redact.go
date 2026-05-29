package redact

import (
	"regexp"
	"strings"
)

var sensitiveKeys = []string{
	"password", "secret", "token", "api_key", "apikey", "auth",
	"credential", "private_key", "access_key", "app_secret",
}

// Env 脱敏环境变量值，匹配敏感 key
func Env(envs []string) []string {
	result := make([]string, len(envs))
	for i, e := range envs {
		result[i] = redactEnvVar(e)
	}
	return result
}

func redactEnvVar(e string) string {
	parts := strings.SplitN(e, "=", 2)
	if len(parts) != 2 {
		return e
	}
	key := strings.ToLower(parts[0])
	for _, s := range sensitiveKeys {
		if strings.Contains(key, s) {
			return parts[0] + "=***REDACTED***"
		}
	}
	return e
}

// Args 脱敏命令行参数中的敏感值
func Args(args []string) []string {
	result := make([]string, len(args))
	for i, a := range args {
		result[i] = redactArg(a)
	}
	return result
}

func redactArg(a string) string {
	// 匹配 --key=value 或 -key value 模式
	re := regexp.MustCompile(`(?i)(--?\w*(?:secret|token|key|password|auth)\w*)=(.+)`)
	return re.ReplaceAllString(a, "${1}=***REDACTED***")
}

// String 脱敏字符串中的敏感值
func String(s string) string {
	// 简单的 URL token 脱敏
	re := regexp.MustCompile(`(?i)(token|key|secret|auth)=[^&\s]+`)
	return re.ReplaceAllString(s, "${1}=***REDACTED***")
}
