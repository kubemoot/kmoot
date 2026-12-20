package client

import (
	"context"
	"crypto/x509"
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
)

// InstallCAConfigMap is the ConfigMap in the operator's namespace where the operator publishes
// the install's CA bundle, the CA that signs the serving certificates of the Services that
// carry bearer tokens (the operator's report Service).
const InstallCAConfigMap = "kubemoot-ca"

// InstallCAKey is the CA bundle's key in InstallCAConfigMap.
const InstallCAKey = "ca.crt"

// InstallCAError is a failure to read a usable CA bundle from the install's CA ConfigMap, so a
// Service's certificate could not be verified and nothing was sent to it.
type InstallCAError struct {
	Namespace, ConfigMap string
	Err                  error
}

func (e *InstallCAError) Error() string {
	return fmt.Sprintf("reading the install CA from ConfigMap %s/%s: %v", e.Namespace, e.ConfigMap, e.Err)
}

func (e *InstallCAError) Unwrap() error { return e.Err }

// VerifiedGatewayClient is GatewayClient for a Service that serves TLS with a certificate the
// install's CA signed. It trusts the CA bundle published in the ConfigMap caConfigMap of the
// Service's namespace and checks that the certificate names <service>.<namespace>.svc, so the
// caller's token goes only to that Service.
func (f *Factory) VerifiedGatewayClient(ctx context.Context, namespace, service, port, caConfigMap string) (rest.Interface, func(), error) {
	return f.gatewayClient(ctx, namespace, service, port, func(ctx context.Context, cfg *rest.Config) error {
		return f.trustInstallCA(ctx, cfg, namespace, service, caConfigMap)
	})
}

// trustInstallCA points cfg at the Service over https and makes it verify the Service's
// certificate against the CA bundle in the ConfigMap.
func (f *Factory) trustInstallCA(ctx context.Context, cfg *rest.Config, namespace, service, caConfigMap string) error {
	cs, err := f.Clientset()
	if err != nil {
		return err
	}
	fail := func(err error) error { return &InstallCAError{Namespace: namespace, ConfigMap: caConfigMap, Err: err} }
	cm, err := cs.CoreV1().ConfigMaps(namespace).Get(ctx, caConfigMap, metav1.GetOptions{})
	if err != nil {
		return fail(err)
	}
	bundle := cm.Data[InstallCAKey]
	if !x509.NewCertPool().AppendCertsFromPEM([]byte(bundle)) {
		return fail(fmt.Errorf("its %s holds no PEM certificate", InstallCAKey))
	}
	cfg.Host = httpsBase(cfg.Host)
	cfg.TLSClientConfig = rest.TLSClientConfig{CAData: []byte(bundle), ServerName: service + "." + namespace + ".svc"}
	return nil
}

// httpsBase is base with its scheme replaced by https. base is always the loopback address
// of a port-forward, which opens before the scheme of the Service behind it is known.
func httpsBase(base string) string {
	if _, rest, ok := strings.Cut(base, "://"); ok {
		base = rest
	}
	return "https://" + base
}
