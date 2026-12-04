//go:build windows

package sign

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"encoding/asn1"
	"errors"
	"fmt"
	"io"
	"math/big"
	"syscall"
	"time"
	"unsafe"

	"github.com/maxb1906/feuillet/internal/pki"
	"github.com/maxb1906/socle/v2/winlite"
)

var (
	crypt32                        = winlite.NewLazySystemDLL("crypt32.dll")
	ncrypt                         = winlite.NewLazySystemDLL("ncrypt.dll")
	procCertOpenStore              = crypt32.NewProc("CertOpenStore")
	procCertCloseStore             = crypt32.NewProc("CertCloseStore")
	procCertEnumCertificates       = crypt32.NewProc("CertEnumCertificatesInStore")
	procCertDuplicate              = crypt32.NewProc("CertDuplicateCertificateContext")
	procCertFree                   = crypt32.NewProc("CertFreeCertificateContext")
	procCertGetProperty            = crypt32.NewProc("CertGetCertificateContextProperty")
	procCryptAcquireCertificateKey = crypt32.NewProc("CryptAcquireCertificatePrivateKey")
	procNCryptSignHash             = ncrypt.NewProc("NCryptSignHash")
	procNCryptFreeObject           = ncrypt.NewProc("NCryptFreeObject")
)

const (
	certStoreProvSystemW              = 10
	certSystemStoreCurrentUser        = 1 << 16
	certStoreReadonly                 = 0x00008000
	certStoreOpenExisting             = 0x00004000
	certKeyProvInfoPropID             = 2
	cryptAcquireOnlyNCryptKey         = 0x00040000
	cryptAcquireCompareKey            = 0x00000004
	bcryptPadPKCS1                    = 0x00000002
	scardWWrongCHV                    = 0x8010006B
	scardWCHVBlocked                  = 0x8010006C
	scardWCancelledByUser             = 0x8010006E
	scardENoSmartcard                 = 0x8010000C
	nteUserCancelled           uint32 = 0x80090036
	errorCancelled             uint32 = 0x800704C7
)

type certContext struct {
	EncodingType uint32
	Encoded      *byte
	Len          uint32
	Info         uintptr
	Store        uintptr
}

type pkcs1PaddingInfo struct {
	AlgID *uint16
}

func openStore(name string) (uintptr, error) {
	n, err := winlite.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	h, _, e := procCertOpenStore.Call(certStoreProvSystemW, 0, 0, certSystemStoreCurrentUser|certStoreReadonly|certStoreOpenExisting, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return 0, fmt.Errorf("magasin %s : %w", name, e)
	}
	return h, nil
}

func ctxDER(ctx uintptr) []byte {
	c := *(**certContext)(unsafe.Pointer(&ctx)) // pointeur renvoyé par crypt32 (mémoire hors du tas Go)
	return append([]byte(nil), unsafe.Slice(c.Encoded, c.Len)...)
}

func hasKey(ctx uintptr) bool {
	var size uint32
	r, _, _ := procCertGetProperty.Call(ctx, certKeyProvInfoPropID, 0, uintptr(unsafe.Pointer(&size)))
	return r != 0 && size > 0
}

// enum parcourt un magasin ; fn reçoit le contexte (dupliqué si gardé).
func enum(store uintptr, fn func(ctx uintptr) bool) {
	var ctx uintptr
	for {
		ctx, _, _ = procCertEnumCertificates.Call(store, ctx)
		if ctx == 0 || !fn(ctx) {
			if ctx != 0 {
				_, _, _ = procCertFree.Call(ctx)
			}
			return
		}
	}
}

// List renvoie les certificats de signature du magasin personnel ayant une
// clé privée (carte eID : certificat « Signature » propagé par le minipilote).
func List() ([]*Cert, error) {
	store, err := openStore("MY")
	if err != nil {
		return nil, err
	}
	defer func() { _, _, _ = procCertCloseStore.Call(store, 0) }()
	var out []*Cert
	now := time.Now()
	enum(store, func(ctx uintptr) bool {
		if c, _, ok := signingCert(ctxDER(ctx), now); ok && hasKey(ctx) {
			out = append(out, c)
		}
		return true
	})
	return out, nil
}

// intermediates : émetteurs du certificat trouvés dans le magasin « CA »
// (eID : « Citizen CA »), sans aucun accès réseau.
func intermediates(leaf *pki.Certificate) [][]byte {
	store, err := openStore("CA")
	if err != nil {
		return nil
	}
	defer func() { _, _, _ = procCertCloseStore.Call(store, 0) }()
	var out [][]byte
	want := leaf.Issuer.Raw
	for depth := 0; depth < 3 && want != nil; depth++ {
		var next []byte
		enum(store, func(ctx uintptr) bool {
			der := ctxDER(ctx)
			c, err := pki.ParseCertificate(der)
			if err == nil && bytes.Equal(c.Subject.Raw, want) {
				out = append(out, der)
				if !bytes.Equal(c.Subject.Raw, c.Issuer.Raw) {
					next = c.Issuer.Raw
				}
				return false
			}
			return true
		})
		want = next
	}
	return out
}

// cngSigner signe avec une clé NCrypt (le minipilote demande le PIN).
type cngSigner struct {
	pub crypto.PublicKey
	key uintptr
	ec  bool
}

func (s *cngSigner) Public() crypto.PublicKey { return s.pub }

func (s *cngSigner) Sign(_ io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	var pad unsafe.Pointer
	var flags uintptr
	if !s.ec {
		alg := "SHA256"
		if opts.HashFunc() == crypto.SHA384 {
			alg = "SHA384"
		}
		a, err := winlite.UTF16PtrFromString(alg)
		if err != nil {
			return nil, err
		}
		pad, flags = unsafe.Pointer(&pkcs1PaddingInfo{AlgID: a}), bcryptPadPKCS1
	}
	var size uint32
	if r, _, _ := procNCryptSignHash.Call(s.key, uintptr(pad), uintptr(unsafe.Pointer(&digest[0])), uintptr(len(digest)), 0, 0, uintptr(unsafe.Pointer(&size)), flags); r != 0 {
		return nil, cngErr(uint32(r))
	}
	sig := make([]byte, size)
	if r, _, _ := procNCryptSignHash.Call(s.key, uintptr(pad), uintptr(unsafe.Pointer(&digest[0])), uintptr(len(digest)), uintptr(unsafe.Pointer(&sig[0])), uintptr(size), uintptr(unsafe.Pointer(&size)), flags); r != 0 {
		return nil, cngErr(uint32(r))
	}
	sig = sig[:size]
	if s.ec { // CNG : r || s ; CMS : SEQUENCE { r, s }
		h := len(sig) / 2
		return asn1.Marshal(struct{ R, S *big.Int }{new(big.Int).SetBytes(sig[:h]), new(big.Int).SetBytes(sig[h:])})
	}
	return sig, nil
}

func cngErr(code uint32) error {
	switch code {
	case scardWWrongCHV:
		return ErrPINWrong
	case scardWCHVBlocked:
		return ErrPINBlocked
	case scardWCancelledByUser, nteUserCancelled, errorCancelled:
		return ErrCancelled
	case scardENoSmartcard:
		return ErrNoCard
	}
	return fmt.Errorf("NCryptSignHash : 0x%08X", code)
}

// Open ouvre le certificat choisi (empreinte SHA-256 ou préfixe ; vide : le
// seul disponible) ; close libère la clé et le certificat.
func Open(sha string) (*Credential, *Cert, func(), error) {
	certs, err := List()
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := pick(certs, sha)
	if err != nil {
		return nil, nil, nil, err
	}
	store, err := openStore("MY")
	if err != nil {
		return nil, nil, nil, err
	}
	var ctx uintptr
	enum(store, func(x uintptr) bool {
		if bytes.Equal(ctxDER(x), c.der) {
			ctx, _, _ = procCertDuplicate.Call(x)
			return false
		}
		return true
	})
	if ctx == 0 {
		_, _, _ = procCertCloseStore.Call(store, 0)
		return nil, nil, nil, ErrNoCert
	}
	var key, spec, free uintptr
	r, _, e := procCryptAcquireCertificateKey.Call(ctx, cryptAcquireOnlyNCryptKey|cryptAcquireCompareKey, 0,
		uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&spec)), uintptr(unsafe.Pointer(&free)))
	closeAll := func() {
		if free != 0 && key != 0 {
			_, _, _ = procNCryptFreeObject.Call(key)
		}
		_, _, _ = procCertFree.Call(ctx)
		_, _, _ = procCertCloseStore.Call(store, 0)
	}
	if r == 0 {
		closeAll()
		var errno syscall.Errno
		if errors.As(e, &errno) && errno != 0 {
			return nil, nil, nil, cngErr(uint32(errno))
		}
		return nil, nil, nil, fmt.Errorf("clé privée : %w", e)
	}
	_, leaf, _ := signingCert(c.der, time.Now())
	_, isEC := leaf.PublicKey.(*ecdsa.PublicKey)
	chain := append([][]byte{c.der}, intermediates(leaf)...)
	return &Credential{Signer: &cngSigner{pub: leaf.PublicKey, key: key, ec: isEC}, Chain: chain}, c, closeAll, nil
}
