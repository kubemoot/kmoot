package client

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kubemoot/kmoot/internal/testca"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	caTestNamespace = "kubemoot"
	caTestService   = "kubemoot-operator-report"
	caTestToken     = "caller-token"
	noPEM           = "holds no PEM certificate"
)

// tlsService is a Service that echoes the Authorization header, serving cert over TLS; reached
// counts the requests that got through to it.
func tlsService(t *testing.T, cert tls.Certificate) (*httptest.Server, *atomic.Int32) {
	reached := &atomic.Int32{}
	return testca.Server(t, cert, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		_, _ = w.Write([]byte(r.Header.Get("Authorization")))
	})), reached
}

// caAPIServer answers a GET of the CA ConfigMap with data, or 404 when data is nil.
func caAPIServer(data map[string]string) *httptest.Server {
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if data == nil || !strings.HasSuffix(r.URL.Path, "/configmaps/"+InstallCAConfigMap) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(metav1.Status{Status: metav1.StatusFailure, Reason: metav1.StatusReasonNotFound, Code: http.StatusNotFound})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(corev1.ConfigMap{
			TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
			ObjectMeta: metav1.ObjectMeta{Name: InstallCAConfigMap, Namespace: caTestNamespace},
			Data:       data,
		})
	}))
}

// callVerified calls the Service at svc through VerifiedGatewayClient with the CA ConfigMap
// the API server holds, and returns the answer or the error.
func callVerified(t *testing.T, svc *httptest.Server, caData map[string]string) (string, error) {
	t.Helper()
	api := caAPIServer(caData)
	defer api.Close()
	f := tlsFactory(t, api.URL, caTestToken, svc.URL)
	rc, stop, err := f.VerifiedGatewayClient(context.Background(), caTestNamespace, caTestService, "8082", InstallCAConfigMap)
	if err != nil {
		return "", err
	}
	defer stop()
	raw, err := rc.Get().Suffix("x").DoRaw(context.Background())
	return string(raw), err
}

func serviceName() string { return caTestService + "." + caTestNamespace + ".svc" }

func TestVerifiedGatewayClient_TrustsTheInstallCAAndSendsTheToken(t *testing.T) {
	ca := testca.New(t)
	svc, _ := tlsService(t, ca.Serving(t, serviceName()))
	got, err := callVerified(t, svc, map[string]string{InstallCAKey: ca.PEM})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "Bearer "+caTestToken) {
		t.Errorf("the Service got %q, want the caller's token", got)
	}
}

func TestVerifiedGatewayClient_Refuses(t *testing.T) {
	ca := testca.New(t)
	other := testca.New(t)
	cases := map[string]struct {
		cert tls.Certificate
		data map[string]string
		want string
	}{
		"a certificate for another Service": {ca.Serving(t, "other.kubemoot.svc"), map[string]string{InstallCAKey: ca.PEM}, "certificate"},
		"a certificate another CA signed":   {other.Serving(t, serviceName()), map[string]string{InstallCAKey: ca.PEM}, "certificate"},
		"no CA ConfigMap":                   {ca.Serving(t, serviceName()), nil, InstallCAConfigMap},
		"a CA ConfigMap without the bundle": {ca.Serving(t, serviceName()), map[string]string{}, noPEM},
		"a blank bundle":                    {ca.Serving(t, serviceName()), map[string]string{InstallCAKey: "  \n"}, noPEM},
		"a bundle that is not PEM":          {ca.Serving(t, serviceName()), map[string]string{InstallCAKey: "garbage"}, noPEM},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, reached := tlsService(t, tc.cert)
			got, err := callVerified(t, svc, tc.data)
			if n := reached.Load(); n != 0 {
				t.Errorf("%d requests reached the Service, want none", n)
			}
			if err == nil {
				t.Fatalf("the call succeeded with %q, want an error", got)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

func TestVerifiedGatewayClient_ACAErrorNamesTheConfigMap(t *testing.T) {
	ca := testca.New(t)
	svc, _ := tlsService(t, ca.Serving(t, serviceName()))
	_, err := callVerified(t, svc, nil)
	var caErr *InstallCAError
	if !errors.As(err, &caErr) || caErr.Namespace != caTestNamespace || caErr.ConfigMap != InstallCAConfigMap {
		t.Fatalf("err = %v, want an InstallCAError for %s/%s", err, caTestNamespace, InstallCAConfigMap)
	}
}

func TestVerifiedGatewayClient_RefusesAnInvalidCaller(t *testing.T) {
	f := NewFactory()
	f.Caller = Caller{Reason: strings.Repeat("x", 201)}
	if _, _, err := f.VerifiedGatewayClient(context.Background(), caTestNamespace, caTestService, "8082", InstallCAConfigMap); err == nil {
		t.Fatal("an invalid caller was accepted")
	}
}

func TestHTTPSBase(t *testing.T) {
	cases := map[string]string{
		"http://127.0.0.1:1234":  "https://127.0.0.1:1234",
		"https://127.0.0.1:1234": "https://127.0.0.1:1234",
		"127.0.0.1:1234":         "https://127.0.0.1:1234",
	}
	for in, want := range cases {
		if got := httpsBase(in); got != want {
			t.Errorf("httpsBase(%q) = %q, want %q", in, got, want)
		}
	}
}
