package test

import (
	"fmt"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type UserClaims struct {
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Admin    int    `json:"admin"`
	jwt.RegisteredClaims
}

var myKey = []byte("gin-gorm-oj-key")

func TestGeneratorToken(t *testing.T) {
	userClaims := &UserClaims{
		Identity: "user",
		Name:     "John Doe",
		Admin:    1,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt: jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, userClaims)
	tokenString, _ := token.SignedString(myKey)
	fmt.Println(tokenString)
}

func TestAnalyseTokens(t *testing.T) {
	tokenString, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &UserClaims{
		Identity: "user",
		Name:     "John Doe",
		Admin:    1,
	}).SignedString(myKey)
	if err != nil {
		t.Fatalf("sign token failed: %v", err)
	}
	claims, err := jwt.ParseWithClaims(tokenString, &UserClaims{}, func(token *jwt.Token) (interface{}, error) {
		return myKey, nil
	})
	if err != nil {
		t.Fatalf("parse token failed: %v", err)
	}
	fmt.Println(claims)
}
