package testca

import (
	"crypto/x509"
	"encoding/pem"
	"testing"
)

const serviceName = "svc.ns.svc"

func verify(t *testing.T, ca CA, other CA, name string) error {
	t.Helper()
	cert := other.Serving(t, serviceName)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(ca.PEM)) {
		t.Fatal("the CA's PEM holds no certificate")
	}
	_, err = leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name})
	return err
}

func TestServingVerifiesAgainstTheCAForItsName(t *testing.T) {
	ca := New(t)
	if err := verify(t, ca, ca, serviceName); err != nil {
		t.Fatal(err)
	}
}

func TestServingRefuses(t *testing.T) {
	ca := New(t)
	cases := map[string]struct {
		signer CA
		name   string
	}{
		"another name":      {ca, "other.ns.svc"},
		"another CA signed": {New(t), serviceName},
	}
	for name, tc := range cases {
		if err := verify(t, ca, tc.signer, tc.name); err == nil {
			t.Errorf("%s: the certificate verified", name)
		}
	}
}

func TestPEMIsOneCertificate(t *testing.T) {
	block, rest := pem.Decode([]byte(New(t).PEM))
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
		t.Fatalf("PEM = block %v, %d bytes after it", block, len(rest))
	}
}

func TestTwoCAsHaveDifferentSerials(t *testing.T) {
	if New(t).cert.SerialNumber.Cmp(New(t).cert.SerialNumber) == 0 {
		t.Fatal("two CAs share a serial number")
	}
}
