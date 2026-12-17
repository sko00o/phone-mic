package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func fingerprint(b []byte) string {
	h := sha256.Sum256(b)
	return strings.ToUpper(hex.EncodeToString(h[:]))
}
func serial() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		panic(err)
	}
	return n.Add(n, big.NewInt(1))
}

type certInfo struct {
	pair             tls.Certificate
	path, leaf, root string
}

// A new signing key is generated once per address, used for one leaf and never
// persisted. Only the leaf key and the two public certificates are stored.
func certificate(dir string, ip net.IP) (certInfo, error) {
	var info certInfo
	dir = filepath.Join(dir, ip.String())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return info, err
	}
	identity := filepath.Join(dir, "identity.pem")
	if err := os.MkdirAll(filepath.Join(dir, "public"), 0700); err != nil {
		return info, err
	}
	info.path = filepath.Join(dir, "public", "PhoneMic-"+ip.String()+".cer")
	now := time.Now()
	load := func() bool {
		pair, err := tls.LoadX509KeyPair(identity, identity)
		if err != nil || len(pair.Certificate) != 2 {
			return false
		}
		leaf, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil || len(leaf.AuthorityKeyId) == 0 || leaf.Subject.CommonName != "" || leaf.VerifyHostname(ip.String()) != nil || now.Add(time.Hour*24).After(leaf.NotAfter) || now.Before(leaf.NotBefore) {
			return false
		}
		root, err := x509.ParseCertificate(pair.Certificate[1])
		if err != nil || leaf.CheckSignatureFrom(root) != nil {
			return false
		}
		pub, err := os.ReadFile(info.path)
		if err != nil || fingerprint(pub) != fingerprint(root.Raw) {
			if os.WriteFile(info.path, root.Raw, 0600) != nil {
				return false
			}
		}
		info.leaf = fingerprint(leaf.Raw)
		info.root = fingerprint(root.Raw)
		info.pair = pair
		return true
	}
	if load() {
		return info, nil
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return info, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return info, err
	}
	ca := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: "Phone Mic Local " + ip.String()},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(180 * 24 * time.Hour),
		BasicConstraintsValid: true, IsCA: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign,
		PermittedDNSDomainsCritical: true, PermittedIPRanges: []*net.IPNet{{IP: ip.To4(), Mask: net.CIDRMask(32, 32)}},
		PermittedDNSDomains: []string{"phonemic.invalid"}}
	root, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return info, err
	}
	ca, err = x509.ParseCertificate(root)
	if err != nil {
		return info, err
	}
	leaf := &x509.Certificate{AuthorityKeyId: ca.SubjectKeyId, SerialNumber: serial(), Subject: pkix.Name{Organization: []string{"Phone Mic"}}, IPAddresses: []net.IP{ip},
		BasicConstraintsValid: true, NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		return info, err
	}
	key, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		return info, err
	}
	var blob []byte
	for _, block := range []pem.Block{{Type: "CERTIFICATE", Bytes: der}, {Type: "CERTIFICATE", Bytes: root}, {Type: "PRIVATE KEY", Bytes: key}} {
		blob = append(blob, pem.EncodeToMemory(&block)...)
	}
	f, err := os.CreateTemp(dir, "new-*")
	if err != nil {
		return info, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(blob)
	cerr := f.Close()
	if err != nil {
		return info, err
	}
	if cerr != nil {
		return info, cerr
	}
	if err = os.Rename(f.Name(), identity); err != nil {
		return info, err
	}
	if !load() {
		return info, fmt.Errorf("Cannot load local HTTPS certificate. 无法载入本地 HTTPS 证书。")
	}
	return info, nil
}
