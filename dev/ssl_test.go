package dev

import (
	"crypto/tls"
	"crypto/x509"
	"path/filepath"
	"testing"
	"time"

	. "github.com/puma/puma-dev/dev/devtest"
	"github.com/stretchr/testify/assert"
)

func TestGeneratePumaDevCertificateAuthority(t *testing.T) {
	tmpPath := "tmp"

	defer MakeDirectoryOrFail(t, tmpPath)()

	testKeyPath := filepath.Join(tmpPath, "testkey.pem")
	testCertPath := filepath.Join(tmpPath, "testcert.pem")

	if err := GeneratePumaDevCertificateAuthority(testCertPath, testKeyPath); err != nil {
		assert.Fail(t, err.Error())
	}

	_, err := tls.LoadX509KeyPair(testCertPath, testKeyPath)

	assert.NoError(t, err)
}

const notBeforeEnvVar = "PUMADEV_LEAF_CERT_NOT_BEFORE"

func TestLeafCertNotBefore_unset(t *testing.T) {
	t.Setenv(notBeforeEnvVar, "")

	assert.WithinDuration(t, time.Now(), leafCertNotBefore(), time.Second)
}

func TestLeafCertNotBefore_negativeDuration(t *testing.T) {
	t.Setenv(notBeforeEnvVar, "-48h")

	assert.WithinDuration(t, time.Now().Add(-48*time.Hour), leafCertNotBefore(), time.Second)
}

func TestLeafCertNotBefore_positiveDurationIsNegated(t *testing.T) {
	t.Setenv(notBeforeEnvVar, "48h")

	assert.WithinDuration(t, time.Now().Add(-48*time.Hour), leafCertNotBefore(), time.Second)
}

func TestLeafCertNotBefore_pastTimestamp(t *testing.T) {
	past := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	t.Setenv(notBeforeEnvVar, past.Format(time.RFC3339))

	assert.WithinDuration(t, past, leafCertNotBefore(), time.Second)
}

func TestLeafCertNotBefore_futureTimestampIgnored(t *testing.T) {
	future := time.Now().Add(72 * time.Hour)
	t.Setenv(notBeforeEnvVar, future.Format(time.RFC3339))

	assert.WithinDuration(t, time.Now(), leafCertNotBefore(), time.Second)
}

func TestLeafCertNotBefore_invalidValueIgnored(t *testing.T) {
	t.Setenv(notBeforeEnvVar, "not-a-real-value")

	assert.WithinDuration(t, time.Now(), leafCertNotBefore(), time.Second)
}

func testCA(t *testing.T) *tls.Certificate {
	tmpPath := "tmp"
	defer MakeDirectoryOrFail(t, tmpPath)()

	certPath := filepath.Join(tmpPath, "ca-cert.pem")
	keyPath := filepath.Join(tmpPath, "ca-key.pem")

	if err := GeneratePumaDevCertificateAuthority(certPath, keyPath); err != nil {
		t.Fatalf("generating test CA: %s", err)
	}

	ca, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatalf("loading test CA: %s", err)
	}

	return &ca
}

func TestMakeCert_notBeforeStillProducesAValidCert(t *testing.T) {
	ca := testCA(t)

	caCert, err := x509.ParseCertificate(ca.Certificate[0])
	assert.NoError(t, err)

	roots := x509.NewCertPool()
	roots.AddCert(caCert)

	cases := map[string]string{
		"unset":             "",
		"negative duration": "-48h",
		"positive duration": "48h",
		"past timestamp":    time.Now().Add(-72 * time.Hour).Format(time.RFC3339),
		"offset large enough to have previously pushed notAfter into the past": "9000h",
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(notBeforeEnvVar, value)

			tlsCert, err := makeCert(ca, "leaf.test")
			assert.NoError(t, err)

			leaf, err := x509.ParseCertificate(tlsCert.Certificate[0])
			assert.NoError(t, err)

			_, err = leaf.Verify(x509.VerifyOptions{
				Roots:       roots,
				CurrentTime: time.Now(),
				KeyUsages:   []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			})
			assert.NoError(t, err, "leaf cert should be currently valid when verified against the CA")
		})
	}
}
