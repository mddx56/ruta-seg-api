package service

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v4"
)

type JWTService interface {
	GenerateAccessToken(userId string, role string, tenantID string) string
	// GenerateAccessTokenForClient fija el cliente de la sesión (web o mobile) en el claim client.
	GenerateAccessTokenForClient(userId string, role string, tenantID string, client string) string
	GenerateRefreshToken() (string, time.Time)
	ValidateToken(token string) (*jwt.Token, error)
	GetUserIDByToken(token string) (string, error)
	GetRoleByToken(token string) (string, error)
	// GetTenantIDByToken devuelve "" en tokens emitidos antes de la multi-tenencia.
	GetTenantIDByToken(token string) (string, error)
}

type jwtCustomClaim struct {
	UserID   string `json:"user_id"`
	Role     string `json:"role"`
	TenantID string `json:"tenant_id"`
	Client   string `json:"client,omitempty"`
	jwt.RegisteredClaims
}

type jwtService struct {
	secretKey     string
	issuer        string
	accessExpiry  time.Duration
	refreshExpiry time.Duration
}

func NewJWTService() JWTService {
	return &jwtService{
		secretKey:     getSecretKey(),
		issuer:        "Template",
		accessExpiry:  time.Hour * 4,
		refreshExpiry: time.Hour * 24 * 7,
	}
}

func getSecretKey() string {
	secretKey := os.Getenv("JWT_SECRET")
	if secretKey == "" {
		log.Fatal("JWT_SECRET no está configurado en las variables de entorno")
	}
	return secretKey
}

func (j *jwtService) GenerateAccessToken(userId string, role string, tenantID string) string {
	return j.GenerateAccessTokenForClient(userId, role, tenantID, "")
}

func (j *jwtService) GenerateAccessTokenForClient(userId string, role string, tenantID string, client string) string {
	claims := jwtCustomClaim{
		userId,
		role,
		tenantID,
		client,
		jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(j.accessExpiry)),
			Issuer:    j.issuer,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tx, err := token.SignedString([]byte(j.secretKey))
	if err != nil {
		log.Println(err)
	}
	return tx
}

func (j *jwtService) GenerateRefreshToken() (string, time.Time) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		log.Println(err)
		return "", time.Time{}
	}

	refreshToken := base64.StdEncoding.EncodeToString(b)
	expiresAt := time.Now().Add(j.refreshExpiry)

	return refreshToken, expiresAt
}

func (j *jwtService) parseToken(t_ *jwt.Token) (any, error) {
	if _, ok := t_.Method.(*jwt.SigningMethodHMAC); !ok {
		return nil, fmt.Errorf("unexpected signing method %v", t_.Header["alg"])
	}
	return []byte(j.secretKey), nil
}

func (j *jwtService) ValidateToken(token string) (*jwt.Token, error) {
	return jwt.Parse(token, j.parseToken)
}

func (j *jwtService) GetUserIDByToken(token string) (string, error) {
	tToken, err := j.ValidateToken(token)
	if err != nil {
		return "", err
	}

	claims, ok := tToken.Claims.(jwt.MapClaims)
	if !ok {
		return "", fmt.Errorf("formato de claims inválido")
	}
	id := fmt.Sprintf("%v", claims["user_id"])
	return id, nil
}

func (j *jwtService) GetRoleByToken(token string) (string, error) {
	tToken, err := j.ValidateToken(token)
	if err != nil {
		return "", err
	}

	claims, ok := tToken.Claims.(jwt.MapClaims)
	if !ok {
		return "", fmt.Errorf("formato de claims inválido")
	}
	role := fmt.Sprintf("%v", claims["role"])
	return role, nil
}

func (j *jwtService) GetTenantIDByToken(token string) (string, error) {
	tToken, err := j.ValidateToken(token)
	if err != nil {
		return "", err
	}

	claims, ok := tToken.Claims.(jwt.MapClaims)
	if !ok {
		return "", fmt.Errorf("formato de claims inválido")
	}
	tenantID, _ := claims["tenant_id"].(string)
	return tenantID, nil
}
