// Package r2 firma URLs de subida para Cloudflare R2 (compatible con S3, AWS Signature V4)
// sin depender de ningún SDK.
package r2

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	region  = "auto"
	service = "s3"
	// PresignTTL es lo que dura una URL de subida.
	PresignTTL = 5 * time.Minute
)

type Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	PublicURL       string
}

func ConfigFromEnv() Config {
	return Config{
		AccountID:       os.Getenv("R2_ACCOUNT_ID"),
		AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
		SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
		Bucket:          os.Getenv("R2_BUCKET"),
		PublicURL:       strings.TrimRight(os.Getenv("R2_PUBLIC_URL"), "/"),
	}
}

// Enabled indica si el almacenamiento está configurado.
func (c Config) Enabled() bool {
	return c.AccountID != "" && c.AccessKeyID != "" && c.SecretAccessKey != "" && c.Bucket != "" && c.PublicURL != ""
}

func (c Config) host() string {
	return c.AccountID + ".r2.cloudflarestorage.com"
}

// PublicURLFor arma el enlace público de un objeto.
func (c Config) PublicURLFor(key string) string {
	return strings.TrimRight(c.PublicURL, "/") + "/" + key
}

// PresignPut devuelve una URL para subir un objeto con PUT. Queda atada al tipo y al tamaño exactos.
func (c Config) PresignPut(key, contentType string, contentLength int64, now time.Time) string {
	headers := map[string]string{
		"content-length": strconv.FormatInt(contentLength, 10),
		"content-type":   contentType,
		"host":           c.host(),
	}
	path := "/" + c.Bucket + "/" + key
	query := signQuery("PUT", c.host(), path, headers, c.AccessKeyID, c.SecretAccessKey, now, int(PresignTTL.Seconds()))
	return "https://" + c.host() + escapePath(path) + "?" + query
}

func escapePath(path string) string {
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}

func awsEscape(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func signQuery(method, host, path string, headers map[string]string, accessKey, secretKey string, now time.Time, expiresSeconds int) string {
	return signWithRegion(region, method, host, path, headers, accessKey, secretKey, now, expiresSeconds)
}

// signWithRegion calcula los parámetros de una URL prefirmada (firma en la query).
func signWithRegion(region, method, host, path string, headers map[string]string, accessKey, secretKey string, now time.Time, expiresSeconds int) string {
	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	scope := day + "/" + region + "/" + service + "/aws4_request"

	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	signedHeaders := strings.Join(names, ";")

	params := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    accessKey + "/" + scope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       strconv.Itoa(expiresSeconds),
		"X-Amz-SignedHeaders": signedHeaders,
	}
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, awsEscape(key)+"="+awsEscape(params[key]))
	}
	canonicalQuery := strings.Join(pairs, "&")

	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name + ":" + strings.TrimSpace(headers[name]) + "\n")
	}

	canonicalRequest := strings.Join([]string{
		method,
		escapePath(path),
		canonicalQuery,
		canonicalHeaders.String(),
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")

	hashed := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{"AWS4-HMAC-SHA256", amzDate, scope, hex.EncodeToString(hashed[:])}, "\n")

	signingKey := hmacSHA256([]byte("AWS4"+secretKey), day)
	signingKey = hmacSHA256(signingKey, region)
	signingKey = hmacSHA256(signingKey, service)
	signingKey = hmacSHA256(signingKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	return fmt.Sprintf("%s&X-Amz-Signature=%s", canonicalQuery, signature)
}
