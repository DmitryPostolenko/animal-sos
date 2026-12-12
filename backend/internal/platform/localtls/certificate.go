package localtls

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"os"
	"time"
)

const (
	CertificatePath = "/run/media-tls/server.pem"
	PrivateKeyPath  = "/run/media-tls/server-key.pem"
	trustPath       = "/run/media-trust/ca.pem"
)

func Healthcheck() error {
	pool := x509.NewCertPool()
	pemBytes, err := os.ReadFile(trustPath)
	if err != nil || !pool.AppendCertsFromPEM(pemBytes) {
		return errors.New("local media upload trust is unavailable")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	response, err := client.Get("https://localhost:8443/healthz")
	if err != nil {
		return errors.New("local media upload is unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return errors.New("local media upload is unavailable")
	}
	return nil
}

func Init() error {
	if pair, err := tls.LoadX509KeyPair(CertificatePath, PrivateKeyPath); err == nil && pair.Leaf != nil {
		roots := x509.NewCertPool()
		if root, err := os.ReadFile(trustPath); err == nil && roots.AppendCertsFromPEM(root) {
			if _, err := pair.Leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "media-store"}); err == nil {
				return nil
			}
		}
	}

	now := time.Now().UTC()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	ca := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "Animal SOS Local Media CA"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := makeCertificate(ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}

	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	host := &x509.Certificate{
		Subject:     pkix.Name{CommonName: "Animal SOS Local Media"},
		NotBefore:   ca.NotBefore,
		NotAfter:    ca.NotAfter,
		DNSNames:    []string{"media-store", "localhost"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	hostDER, err := makeCertificate(host, ca, &serverKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(serverKey)
	if err != nil {
		return err
	}
	for _, file := range []struct {
		path, label string
		data        []byte
		mode        os.FileMode
	}{
		{CertificatePath, "CERTIFICATE", hostDER, 0o444},
		{PrivateKeyPath, "PRIVATE KEY", keyDER, 0o400},
		{trustPath, "CERTIFICATE", caDER, 0o444},
	} {
		if err := os.WriteFile(file.path, pem.EncodeToMemory(&pem.Block{Type: file.label, Bytes: file.data}), file.mode); err != nil {
			return err
		}
		if err := os.Chown(file.path, 65532, 65532); err != nil {
			return err
		}
	}
	return nil
}

func makeCertificate(cert, issuer *x509.Certificate, public *ecdsa.PublicKey, signer *ecdsa.PrivateKey) ([]byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	cert.SerialNumber = serial.Add(serial, big.NewInt(1))
	return x509.CreateCertificate(rand.Reader, cert, issuer, public, signer)
}
