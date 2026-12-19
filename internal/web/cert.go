// Локальный центр сертификации и сертификаты доменов.
package web

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/Programator63/WLH/internal/core"
)

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n
}

func LoadCA() error {
	crtPath, keyPath := filepath.Join(core.DataDir, "ca.crt"), filepath.Join(core.DataDir, "ca.key")
	if _, err := os.Stat(crtPath); err == nil {
		// существующий CA не перевыпускаем молча: он может быть уже добавлен в доверенные
		pair, err := tls.LoadX509KeyPair(crtPath, keyPath)
		if err != nil {
			return fmt.Errorf(core.Tr("не удалось прочитать CA в %s: %w"), core.DataDir, err)
		}
		caKey = pair.PrivateKey.(*ecdsa.PrivateKey)
		caCert, err = x509.ParseCertificate(pair.Certificate[0])
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: "Lokal Local CA", Organization: []string{"Lokal"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		IsCA:         true, BasicConstraintsValid: true, MaxPathLenZero: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDer, _ := x509.MarshalECPrivateKey(key)
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDer}), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(crtPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return err
	}
	caKey = key
	caCert, err = x509.ParseCertificate(der)
	return err
}

// certFor выпускает сертификат только для настроенных доменов; хранит в памяти.
func certFor(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	core.Mu.Lock()
	defer core.Mu.Unlock()
	s := core.SiteByHost(hello.ServerName)
	if s == nil {
		return nil, errors.New(core.Tr("домен не настроен: ") + hello.ServerName)
	}
	if c := leafs[s.Domain]; c != nil && time.Until(c.Leaf.NotAfter) > 24*time.Hour {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: s.Domain},
		DNSNames:     []string{s.Domain, "*." + s.Domain},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(0, 0, 397), // браузеры отклоняют серверные сертификаты длиннее ~13 месяцев
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, caCert, &key.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	leaf, _ := x509.ParseCertificate(der)
	c := &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
	leafs[s.Domain] = c
	return c, nil
}

var trustChecked time.Time

func CheckTrust() bool {
	core.Mu.Lock()
	t := trusted
	recent := time.Since(trustChecked) < 10*time.Second // не запускаем security на каждый опрос
	if !recent {
		trustChecked = time.Now()
	}
	core.Mu.Unlock()
	if !t && !recent {
		_, err := core.Run("security", "verify-cert", "-c", filepath.Join(core.DataDir, "ca.crt"))
		t = err == nil
		core.Mu.Lock()
		trusted = t
		core.Mu.Unlock()
	}
	return t
}

var leafs = map[string]*tls.Certificate{}

var trusted bool

var caCert *x509.Certificate

var caKey *ecdsa.PrivateKey
