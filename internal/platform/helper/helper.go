package helper

import (
	"crypto/md5"
	"crypto/tls"
	"errors"
	"fmt"
	"gin_gorm_oj/internal/domain/define"
	"gin_gorm_oj/internal/platform/config"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jordan-wright/email"
	uuid "github.com/satori/go.uuid"
	"golang.org/x/crypto/bcrypt"
)

func GetMd5(s string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(s)))
}

func HashPassword(password string) (string, error) {
	cost := getEnvInt("BCRYPT_COST", bcrypt.DefaultCost)
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = bcrypt.DefaultCost
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func ComparePassword(storedHash, plain string) bool {
	if storedHash == "" || plain == "" {
		return false
	}
	// Backward compatibility for old MD5 records.
	if !strings.HasPrefix(storedHash, "$2") {
		return storedHash == GetMd5(plain)
	}
	return bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(plain)) == nil
}

type UserClaims struct {
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Admin    int    `json:"admin"`
	jwt.RegisteredClaims
}

func GenerateUUID() string {
	return uuid.NewV1().String()
}
func GenerateToken(identity, name string, admin int) (string, error) {
	expHours := getEnvInt("JWT_EXPIRE_HOURS", 24)
	now := time.Now()
	userClaim := UserClaims{
		Identity: identity,
		Name:     name,
		Admin:    admin,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(expHours) * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "gin-gorm-oj",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, userClaim)
	tokenString, err := token.SignedString(jwtKey())
	if err != nil {
		return "", err
	}
	return tokenString, nil
}
func AnalysisToken(token string) (*UserClaims, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("empty token")
	}
	userClaim := new(UserClaims)
	claims, err := jwt.ParseWithClaims(token, userClaim, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return jwtKey(), nil
	})
	if err != nil {
		return nil, err
	}
	if claims == nil || !claims.Valid {
		return nil, errors.New("invalid token")
	}
	return userClaim, nil
}
func SendCode(Email, Code string) error {
	smtpUser := getEnv("SMTP_USER", "rezarc@qq.com")
	smtpPass := getEnv("SMTP_PASS", "")
	smtpHost := getEnv("SMTP_HOST", "smtp.qq.com")
	smtpPort := getEnv("SMTP_PORT", "465")
	smtpFrom := getEnv("SMTP_FROM", "Get <"+smtpUser+">")
	tlsSkipVerify := getEnvBool("SMTP_TLS_SKIP_VERIFY", true)
	if smtpPass == "" {
		return fmt.Errorf("SMTP_PASS is empty")
	}
	if strings.TrimSpace(smtpHost) == "" {
		return fmt.Errorf("SMTP_HOST is empty")
	}
	if strings.TrimSpace(smtpPort) == "" {
		return fmt.Errorf("SMTP_PORT is empty")
	}

	e := email.NewEmail()
	e.From = smtpFrom
	e.To = []string{Email}
	e.Subject = "验证码"
	e.HTML = []byte("验证码<b>" + Code + "</b>")

	addr := smtpHost + ":" + smtpPort
	err := e.SendWithTLS(addr, smtp.PlainAuth("", smtpUser, smtpPass, smtpHost),
		&tls.Config{InsecureSkipVerify: tlsSkipVerify, ServerName: smtpHost})
	if err != nil {
		return err
	}
	return nil
}
func CodeSave(code []byte, uuid string, codeType int) (string, error) {
	dirName := "./code/" + uuid
	fileName := sourceFileNameByType(codeType)
	path := filepath.Join(dirName, fileName)
	if err := os.MkdirAll(dirName, os.ModePerm); err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(code); err != nil {
		return "", err
	}
	return path, nil
}

func jwtKey() []byte {
	return []byte(config.GetString("JWT_SECRET", "gin-gorm-oj-key"))
}

func sourceFileNameByType(codeType int) string {
	switch codeType {
	case define.CodeTypeC:
		return "main.c"
	case define.CodeTypeCpp:
		return "main.cpp"
	case define.CodeTypeJava:
		return "Main.java"
	case define.CodeTypePython:
		return "main.py"
	case define.CodeTypeCSharp:
		return "Program.cs"
	case define.CodeTypePHP:
		return "main.php"
	case define.CodeTypeRust:
		return "main.rs"
	default:
		return "main.go"
	}
}

func getEnv(key, fallback string) string        { return config.GetString(key, fallback) }
func getEnvInt(key string, fallback int) int    { return config.GetInt(key, fallback) }
func getEnvBool(key string, fallback bool) bool { return config.GetBool(key, fallback) }
