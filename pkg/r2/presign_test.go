package r2

import (
	"strings"
	"testing"
	"time"
)

// Ejemplo oficial de la documentación de AWS para URLs prefirmadas (GET de un objeto de S3).
// La región y el servicio de R2 son otros, así que se calcula con los de ese ejemplo.
func TestSignQueryMatchesAWSDocumentation(t *testing.T) {
	const expected = "aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"

	got := signWithRegion("us-east-1", "GET", "examplebucket.s3.amazonaws.com", "/test.txt",
		map[string]string{"host": "examplebucket.s3.amazonaws.com"},
		"AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC), 86400)

	if !strings.HasSuffix(got, "X-Amz-Signature="+expected) {
		t.Fatalf("firma distinta a la de AWS:\n%s", got)
	}
}

func TestPresignPutIsBoundToTypeAndSize(t *testing.T) {
	config := Config{AccountID: "acc", AccessKeyID: "key", SecretAccessKey: "secret", Bucket: "bucket", PublicURL: "https://fotos.example.com/"}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

	url := config.PresignPut("t1/v1/a.webp", "image/webp", 1000, now)

	for _, part := range []string{
		"https://acc.r2.cloudflarestorage.com/bucket/t1/v1/a.webp?",
		"X-Amz-Expires=300",
		"X-Amz-SignedHeaders=content-length%3Bcontent-type%3Bhost",
	} {
		if !strings.Contains(url, part) {
			t.Errorf("falta %q en %s", part, url)
		}
	}
	if other := config.PresignPut("t1/v1/a.webp", "image/webp", 2000, now); other == url {
		t.Error("cambiar el tamaño debe cambiar la firma")
	}
	if config.PublicURLFor("t1/v1/a.webp") != "https://fotos.example.com/t1/v1/a.webp" {
		t.Errorf("URL pública mal armada: %s", config.PublicURLFor("t1/v1/a.webp"))
	}
}

func TestEnabledNeedsEveryValue(t *testing.T) {
	if (Config{}).Enabled() {
		t.Error("sin variables no debe estar habilitado")
	}
	full := Config{AccountID: "a", AccessKeyID: "b", SecretAccessKey: "c", Bucket: "d", PublicURL: "e"}
	if !full.Enabled() {
		t.Error("con todas las variables debe estar habilitado")
	}
}
